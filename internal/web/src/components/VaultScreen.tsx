import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { api, ApiError } from '../api'
import type { Entry, EntryInput, Status } from '../types'
import { categoryColor, formatClock } from '../lib/format'
import { filterEntries } from '../lib/filter'
import {
  applyFontScale,
  DEFAULT_CLIPBOARD_CLEAR_MS,
  loadFontScale,
  saveFontScale,
} from '../lib/preferences'
import {
  cancelSensitiveClear,
  copyToClipboard,
  flushSensitiveClear,
  scheduleSensitiveClear,
  setClipboardClearDelayMs,
} from '../lib/clipboard'
import { useIdleLock } from '../hooks/useIdleLock'
import { CategoryManager } from './CategoryManager'
import { DonationDialog } from './DonationDialog'
import { SettingsDialog } from './SettingsDialog'
import { EntryDetail } from './EntryDetail'
import { EntryEditor } from './EntryEditor'
import {
  ArrowLeftIcon,
  HeartIcon,
  LockIcon,
  LogoMark,
  PlusIcon,
  SearchIcon,
  SettingsIcon,
  ShieldIcon,
} from './Icons'

type Props = {
  status: Status
  onLocked: () => void
}

type Toast = { id: number; text: string }

type EditorState = { open: boolean; entry: Entry | null }

export function VaultScreen({ status, onLocked }: Props) {
  const [entries, setEntries] = useState<Entry[]>([])
  const [cats, setCats] = useState<string[]>([])
  const [loading, setLoading] = useState(true)
  const [query, setQuery] = useState('')
  const [category, setCategory] = useState('')
  const [selectedId, setSelectedId] = useState('')
  const [editor, setEditor] = useState<EditorState>({ open: false, entry: null })
  const [managing, setManaging] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [donationOpen, setDonationOpen] = useState(false)
  const [fontScale, setFontScale] = useState<number>(loadFontScale)
  const [clipboardClearMs, setClipboardClearMs] = useState<number>(DEFAULT_CLIPBOARD_CLEAR_MS)
  const [toasts, setToasts] = useState<Toast[]>([])
  const narrow = useNarrowLayout()
  const searchRef = useRef<HTMLInputElement>(null)
  const toastSeq = useRef(0)
  const locking = useRef(false)

  const notify = useCallback((text: string) => {
    const id = toastSeq.current + 1
    toastSeq.current = id
    setToasts((prev) => [...prev, { id, text }])
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((item) => item.id !== id))
    }, 2400)
  }, [])

  const handleError = useCallback(
    (err: unknown) => {
      if (err instanceof ApiError && err.status === 401) {
        onLocked()
        return
      }
      notify(err instanceof Error ? err.message : '操作失败')
    },
    [notify, onLocked],
  )

  const lock = useCallback(async () => {
    if (locking.current) return
    locking.current = true
    flushSensitiveClear()
    try {
      await api.lock()
    } catch {
      // 锁定失败也要清理本地状态
    } finally {
      locking.current = false
      onLocked()
    }
  }, [onLocked])

  const closeEditor = useCallback(() => {
    setEditor({ open: false, entry: null })
  }, [])

  useEffect(() => {
    let cancelled = false
    Promise.all([api.list(), api.categories()])
      .then(([list, categories]) => {
        if (cancelled) return
        setEntries(list)
        setCats(categories)
      })
      .catch((err: unknown) => {
        if (cancelled) return
        if (err instanceof ApiError && err.status === 401) onLocked()
        else notify(err instanceof Error ? err.message : '加载保险库失败')
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [notify, onLocked])

  // 挂载后拉取服务端配置的剪贴板清空延时，注入到剪贴板模块与本地状态。
  useEffect(() => {
    let cancelled = false
    api
      .fetchSettings()
      .then((settings) => {
        if (cancelled) return
        const ms = settings.clipboard_clear_seconds * 1000
        setClipboardClearMs(ms)
        setClipboardClearDelayMs(ms)
      })
      .catch(() => {
        // 拉取失败时保持默认值，不影响条目加载
      })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const mod = event.ctrlKey || event.metaKey
      if (mod && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        searchRef.current?.focus()
        searchRef.current?.select()
      }
      if (mod && event.key.toLowerCase() === 'l') {
        event.preventDefault()
        void lock()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [lock])

  // 离开保险库（锁定/卸载）时，若口令仍在剪贴板则立即清空。
  useEffect(() => {
    return () => flushSensitiveClear()
  }, [])

  const counts = useMemo(() => {
    const map = new Map<string, number>()
    for (const entry of entries) {
      map.set(entry.category, (map.get(entry.category) ?? 0) + 1)
    }
    return map
  }, [entries])

  const visible = useMemo(() => filterEntries(entries, query, category), [entries, query, category])

  const selected = entries.find((entry) => entry.id === selectedId) ?? null
  const detailRef = useRef<HTMLElement>(null)

  // 分类或搜索条件变化后，让选中项跟随可见列表，避免明细区停留在其他分类的条目
  // 窄屏下明细区是全屏浮层，不主动选中，否则一进页面就会盖住列表
  useEffect(() => {
    if (visible.length === 0) {
      if (selectedId) setSelectedId('')
      return
    }
    if (!visible.some((entry) => entry.id === selectedId)) {
      setSelectedId(narrow ? '' : visible[0].id)
    }
  }, [visible, selectedId, narrow])

  useEffect(() => {
    detailRef.current?.scrollTo({ top: 0 })
  }, [selectedId])

  const copy = useCallback(
    async (label: string, value: string) => {
      if (!value) {
        notify(`${label}为空`)
        return
      }
      try {
        await copyToClipboard(value)
        notify(`${label}已复制到剪贴板`)
        if (label === '口令') {
          scheduleSensitiveClear(value, () => notify('剪贴板已自动清空'))
        } else {
          cancelSensitiveClear()
        }
      } catch {
        notify('复制失败，请手动选择文本')
      }
    },
    [notify],
  )

  const save = useCallback(
    async (input: EntryInput) => {
      try {
        if (editor.entry) {
          const updated = await api.update(editor.entry.id, input)
          setEntries((prev) => prev.map((item) => (item.id === updated.id ? updated : item)))
          setSelectedId(updated.id)
          notify('条目已更新')
        } else {
          const created = await api.create(input)
          setEntries((prev) => [created, ...prev])
          setSelectedId(created.id)
          notify('条目已创建')
        }
        setEditor({ open: false, entry: null })
        // 新分类插入到系统分类“未分类”之前，保证它始终排在最后一项。
        const nextCategory = input.category.trim() || '未分类'
        setCats((prev) => {
          if (prev.includes(nextCategory)) return prev
          const idx = prev.indexOf('未分类')
          return idx < 0 ? [...prev, nextCategory] : [...prev.slice(0, idx), nextCategory, ...prev.slice(idx)]
        })
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          onLocked()
          throw new Error('保险库已锁定')
        }
        throw err
      }
    },
    [editor.entry, notify, onLocked],
  )

  const remove = useCallback(async () => {
    if (!selected) return
    try {
      await api.remove(selected.id)
      setEntries((prev) => prev.filter((item) => item.id !== selected.id))
      setSelectedId('')
      notify('条目已删除')
    } catch (err) {
      handleError(err)
    }
  }, [selected, notify, handleError])

  const addCategory = useCallback(
    async (name: string) => {
      try {
        setCats(await api.addCategory(name))
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) onLocked()
        throw err
      }
    },
    [onLocked],
  )

  const renameCategory = useCallback(
    async (from: string, to: string) => {
      try {
        setCats(await api.renameCategory(from, to))
        setEntries(await api.list())
        setCategory((current) => (current === from ? to : current))
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) onLocked()
        throw err
      }
    },
    [onLocked],
  )

  const deleteCategory = useCallback(
    async (name: string) => {
      try {
        setCats(await api.deleteCategory(name))
        setEntries(await api.list())
        setCategory((current) => (current === name ? '' : current))
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) onLocked()
        throw err
      }
    },
    [onLocked],
  )

  const changeFontScale = useCallback((value: number) => {
    setFontScale(value)
    applyFontScale(value)
    saveFontScale(value)
  }, [])

  const changeClipboardClear = useCallback((ms: number) => {
    setClipboardClearMs(ms)
    setClipboardClearDelayMs(ms)
    cancelSensitiveClear() // 立即生效：取消已排程的清空
  }, [])

  const changePassword = useCallback(
    async (current: string, next: string) => {
      try {
        await api.changePassword(current, next)
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) onLocked()
        throw err
      }
      notify('主密码已更新')
    },
    [notify, onLocked],
  )

  return (
    <div className="vault">
      <aside className="rail">
        <div className="rail-head">
          <span className="rail-mark">
            <LogoMark size={22} />
          </span>
          <span className="rail-title">
            <span className="rail-name">SPM</span>
            <span className="rail-sub">本地保险库</span>
          </span>
        </div>

        <button
          type="button"
          className="btn primary wide"
          onClick={() => setEditor({ open: true, entry: null })}
        >
          <PlusIcon size={16} />
          新建条目
        </button>

        <nav className="cats" aria-label="分类">
          <button
            type="button"
            className={category === '' ? 'cat active' : 'cat'}
            onClick={() => setCategory('')}
          >
            <span>全部条目</span>
            <em>{entries.length}</em>
          </button>
          {cats.map((name) => (
            <button
              key={name}
              type="button"
              className={category === name ? 'cat active' : 'cat'}
              onClick={() => setCategory(name)}
            >
              <i className="dot" style={{ background: categoryColor(name) }} />
              <span>{name}</span>
              <em>{counts.get(name) ?? 0}</em>
            </button>
          ))}
          <button type="button" className="cat manage" onClick={() => setManaging(true)}>
            <SettingsIcon size={14} />
            <span>管理分类</span>
          </button>
        </nav>

        <div className="rail-foot">
          <IdleIndicator idleSeconds={status.idleSeconds} onExpire={lock} />
          <button type="button" className="donate-strip" onClick={() => setDonationOpen(true)}>
            <HeartIcon size={14} />
            支持开源 · 自愿打赏
          </button>
          <button type="button" className="btn lock wide" onClick={() => void lock()}>
            <LockIcon size={15} />
            锁定保险库
          </button>
          <p className="rail-note">
            <ShieldIcon size={12} /> 密钥仅驻留内存
          </p>
        </div>
      </aside>

      <main className="main">
        <header className="topbar">
          <div className="search">
            <SearchIcon size={16} />
            <input
              ref={searchRef}
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="搜索标题、账号、分类…"
              aria-label="搜索条目"
              spellCheck={false}
            />
            <kbd>Ctrl K</kbd>
          </div>
          <div className="topbar-meta">
            {query.trim()
              ? `全库搜索 ${visible.length} 条`
              : category
                ? `${visible.length} / ${entries.length} 条`
                : `${entries.length} 条`}
          </div>
          <button
            type="button"
            className="btn ghost small top-settings"
            onClick={() => setSettingsOpen(true)}
          >
            <SettingsIcon size={15} />
            设置
          </button>
        </header>

        <div className="pane">
          <section className="list-pane" aria-label="条目列表">
            {loading ? (
              <p className="list-empty">正在解密条目…</p>
            ) : visible.length === 0 ? (
              <div className="list-empty">
                <p>{entries.length === 0 ? '保险库还是空的。' : '没有匹配的条目。'}</p>
                {entries.length === 0 && (
                  <button
                    type="button"
                    className="btn ghost small"
                    onClick={() => setEditor({ open: true, entry: null })}
                  >
                    创建第一条记录
                  </button>
                )}
              </div>
            ) : (
              <ul className="entry-list">
                {visible.map((entry, index) => (
                  <li key={entry.id}>
                    <button
                      type="button"
                      className={entry.id === selectedId ? 'entry-row selected' : 'entry-row'}
                      onClick={() => setSelectedId(entry.id)}
                      style={{ animationDelay: `${Math.min(index, 10) * 26}ms` }}
                    >
                      <i className="entry-dot" style={{ background: categoryColor(entry.category) }} />
                      <span className="entry-text">
                        <span className="entry-title">{entry.title}</span>
                        <span className="entry-sub">
                          {entry.username || entry.email || '未填写账号'}
                        </span>
                      </span>
                      <span className="entry-cat">{entry.category}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section
            ref={detailRef}
            className={selected ? 'detail-pane' : 'detail-pane is-empty'}
          >
            {selected ? (
              <>
                <button
                  type="button"
                  className="btn ghost small back-btn"
                  onClick={() => setSelectedId('')}
                >
                  <ArrowLeftIcon size={15} />
                  返回列表
                </button>
                <EntryDetail
                  key={selected.id}
                  entry={selected}
                  onEdit={() => setEditor({ open: true, entry: selected })}
                  onDelete={() => void remove()}
                  onCopy={copy}
                  onError={handleError}
                />
              </>
            ) : (
              <div className="detail-empty">
                <span className="detail-empty-mark">⌘</span>
                <p>从左侧选择一条记录</p>
                <span className="detail-empty-hint">所有字段解密后仅在此页面呈现</span>
              </div>
            )}
          </section>
        </div>
      </main>

      <footer className="app-footer">
        <span className="footer-name">Secure Password Manager</span>
        <span className="footer-meta">v{status.version} · by Robin.Young</span>
      </footer>

      {editor.open && (
        <EntryEditor
          entry={editor.entry}
          categories={cats}
          onClose={closeEditor}
          onSave={save}
          onError={handleError}
        />
      )}

      {managing && (
        <CategoryManager
          categories={cats}
          counts={counts}
          onClose={() => setManaging(false)}
          onAdd={addCategory}
          onRename={renameCategory}
          onDelete={deleteCategory}
        />
      )}

      {donationOpen && <DonationDialog onClose={() => setDonationOpen(false)} />}

      {settingsOpen && (
        <SettingsDialog
          scale={fontScale}
          onChange={changeFontScale}
          clipboardClearMs={clipboardClearMs}
          onClipboardClearChange={changeClipboardClear}
          onChangePassword={changePassword}
          onClose={() => setSettingsOpen(false)}
        />
      )}

      <div className="toasts" aria-live="polite">
        {toasts.map((toast) => (
          <div key={toast.id} className="toast">
            {toast.text}
          </div>
        ))}
      </div>
    </div>
  )
}

type IdleIndicatorProps = {
  idleSeconds: number
  onExpire: () => void
}

/** 独立组件承载每秒倒计时，避免整页重渲染影响正在编辑的输入框焦点。 */
function IdleIndicator({ idleSeconds, onExpire }: IdleIndicatorProps) {
  const remaining = useIdleLock(idleSeconds, onExpire)
  return (
    <div className={remaining <= 60 ? 'idle urgent' : 'idle'}>
      <span>自动锁定</span>
      <b>{formatClock(remaining)}</b>
    </div>
  )
}

const NARROW_QUERY = '(max-width: 960px)'

/** 与样式表里的窄屏断点保持一致：窄屏时明细区改为全屏浮层。 */
function useNarrowLayout(): boolean {
  const [narrow, setNarrow] = useState(() => window.matchMedia(NARROW_QUERY).matches)

  useEffect(() => {
    const query = window.matchMedia(NARROW_QUERY)
    const onChange = (event: MediaQueryListEvent) => setNarrow(event.matches)
    setNarrow(query.matches)
    query.addEventListener('change', onChange)
    return () => query.removeEventListener('change', onChange)
  }, [])

  return narrow
}
