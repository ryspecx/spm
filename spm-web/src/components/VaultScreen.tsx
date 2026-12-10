import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { ApiError, client } from '../api/client'
import type { CreateEntryResult, EntryView, Settings, Snapshot } from '../types'
import { AutoLockTimer } from './AutoLockTimer'
import { CategoryManager } from './CategoryManager'
import { DonateModal } from './DonateModal'
import { EntryDetail } from './EntryDetail'
import { EntryFormModal } from './EntryFormModal'
import { EntryList } from './EntryList'
import { DownloadIcon, GiftIcon, LockIcon, MenuIcon, PaletteIcon, SearchIcon, SettingsIcon, ShieldIcon } from './Icons'
import { ConfirmDialog } from './Modal'
import { SettingsModal } from './SettingsModal'
import { Sidebar } from './Sidebar'
import { ThemePicker } from './ThemePicker'
import { Toast } from './Toast'
import { applyTheme, readStoredTheme, THEME_STORAGE_KEY, type ThemeId } from '../theme'

interface VaultScreenProps {
  initialSnapshot: Snapshot
  onLocked: () => void
}

interface ToastState {
  message: string
  kind: 'info' | 'error'
}

/** 窄屏内容区面板：默认只看条目列表，其余通过菜单呼出。 */
type Pane = 'list' | 'sidebar' | 'detail'

const PANE_ITEMS: { id: Pane; label: string }[] = [
  { id: 'list', label: '条目列表' },
  { id: 'sidebar', label: '分类' },
  { id: 'detail', label: '条目详情' },
]

/** 监听媒体查询，判断是否进入窄屏紧凑布局。 */
function useCompact(query = '(max-width: 980px)') {
  const [compact, setCompact] = useState(() => window.matchMedia(query).matches)
  useEffect(() => {
    const mq = window.matchMedia(query)
    const onChange = () => setCompact(mq.matches)
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [query])
  return compact
}

/** 已解锁状态下的主界面。 */
export function VaultScreen({ initialSnapshot, onLocked }: VaultScreenProps) {
  const [snapshot, setSnapshot] = useState<Snapshot>(initialSnapshot)
  const [selectedCategory, setSelectedCategory] = useState<string | null>(initialSnapshot.categories[0] ?? null)
  const [selectedEntryId, setSelectedEntryId] = useState<string | null>(null)
  const [search, setSearch] = useState('')
  const [toast, setToast] = useState<ToastState | null>(null)
  const [formTarget, setFormTarget] = useState<EntryView | 'new' | null>(null)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [donateOpen, setDonateOpen] = useState(false)
  const [manageOpen, setManageOpen] = useState(false)
  const [backupOpen, setBackupOpen] = useState(false)
  const [deleteEntry, setDeleteEntry] = useState<EntryView | null>(null)
  const [pane, setPane] = useState<Pane>('list')
  const [menuOpen, setMenuOpen] = useState(false)
  const [themeOpen, setThemeOpen] = useState(false)
  const [theme, setTheme] = useState<ThemeId>(readStoredTheme)
  const compact = useCompact()
  const menuRef = useRef<HTMLDivElement | null>(null)
  const [zoom, setZoom] = useState<number>(() => {
    const stored = Number(window.localStorage.getItem('spm.zoom') ?? '1')
    return Number.isFinite(stored) && stored >= 0.85 && stored <= 1.4 ? stored : 1
  })
  const toastTimer = useRef<number | null>(null)
  const idleSeconds = Math.max(snapshot.settings.idle_timeout_seconds, 5)

  const showToast = useCallback((message: string, kind: 'info' | 'error' = 'info') => {
    setToast({ message, kind })
    if (toastTimer.current) {
      window.clearTimeout(toastTimer.current)
    }
    toastTimer.current = window.setTimeout(() => setToast(null), 2600)
  }, [])

  const handleError = useCallback(
    (error: unknown) => {
      if (error instanceof ApiError && error.code === 'locked') {
        onLocked()
        return
      }
      showToast(error instanceof Error ? error.message : '操作失败', 'error')
    },
    [onLocked, showToast],
  )

  // 字体大小与缩放。
  useEffect(() => {
    document.documentElement.dataset.font = snapshot.settings.font_size
  }, [snapshot.settings.font_size])

  useEffect(() => {
    document.documentElement.style.setProperty('--ui-scale', String(zoom))
    window.localStorage.setItem('spm.zoom', String(zoom))
  }, [zoom])

  // 页面风格：应用到根元素并保存在浏览器本地。
  useEffect(() => {
    applyTheme(theme)
    window.localStorage.setItem(THEME_STORAGE_KEY, theme)
  }, [theme])

  // 分类被删除后自动回到“全部条目”，无需在 effect 中回写状态。
  const activeCategory =
    selectedCategory && snapshot.categories.includes(selectedCategory) ? selectedCategory : null

  const counts = useMemo(() => {
    const map: Record<string, number> = {}
    for (const entry of snapshot.entries) {
      map[entry.category] = (map[entry.category] ?? 0) + 1
    }
    return map
  }, [snapshot.entries])

  const filtered = useMemo(() => {
    const keyword = search.trim().toLowerCase()
    return snapshot.entries.filter((entry) => {
      if (!keyword) {
        return !activeCategory || entry.category === activeCategory
      }
      // 全局搜索：命中标题、账号、分类、绑定邮箱或绑定手机号。
      return [entry.title, entry.account, entry.category, entry.bind_email, entry.bind_phone]
        .join('\n')
        .toLowerCase()
        .includes(keyword)
    })
  }, [snapshot.entries, activeCategory, search])

  // 选中的条目被过滤掉时，直接回落到列表首条，避免用 effect 回写选中状态。
  const currentEntry = filtered.find((entry) => entry.id === selectedEntryId) ?? filtered[0] ?? null

  useEffect(() => {
    return () => {
      if (toastTimer.current) {
        window.clearTimeout(toastTimer.current)
      }
    }
  }, [])

  // 点击菜单外部时收起切换菜单。
  useEffect(() => {
    if (!menuOpen) {
      return
    }
    function onPointerDown(event: MouseEvent) {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuOpen(false)
      }
    }
    document.addEventListener('mousedown', onPointerDown)
    return () => document.removeEventListener('mousedown', onPointerDown)
  }, [menuOpen])

  async function lockVault() {
    try {
      await client.lock()
    } catch {
      // 即使请求失败也回到解锁界面。
    }
    onLocked()
  }

  async function backup() {
    setBackupOpen(false)
    try {
      const result = await client.backupVault()
      showToast(`已备份 ${result.filename} `)
    } catch (error) {
      handleError(error)
    }
  }

  function onEntrySaved(result: CreateEntryResult) {
    setSnapshot(result.snapshot)
    setFormTarget(null)
    setSearch('')
    setSelectedCategory(result.entry.category)
    setSelectedEntryId(result.entry.id)
    showToast('密码条目已保存')
  }

  // 全局搜索：输入关键词时自动切到“全部条目”，避免分类筛选挡住搜索结果。
  function handleSearch(value: string) {
    setSearch(value)
    if (value.trim()) {
      setSelectedCategory(null)
    }
    setSelectedEntryId(null)
  }

  async function confirmDeleteEntry() {
    if (!deleteEntry) {
      return
    }
    const target = deleteEntry
    setDeleteEntry(null)
    try {
      const next = await client.deleteEntry(target.id)
      setSnapshot(next)
      showToast('密码条目已删除')
    } catch (error) {
      handleError(error)
    }
  }

  function onSettingsSaved(next: Snapshot) {
    setSnapshot(next)
    setSettingsOpen(false)
    showToast('设置已保存')
  }

  function previewFont(font: Settings['font_size']) {
    document.documentElement.dataset.font = font
  }

  return (
    <div className="app">
      <header className="topbar">
        <div className="topbar-brand">
          <span className="topbar-logo">
            <ShieldIcon size={20} />
          </span>
          <span className="topbar-name">spm</span>
          <span className="topbar-divider" />
          <span className="topbar-desc">安全密码库</span>
        </div>
        <div className="search-box global-search">
          <SearchIcon size={17} />
          <input
            value={search}
            onChange={(event) => handleSearch(event.target.value)}
            placeholder="全局搜索：标题 / 账号 / 邮箱 / 分类"
            aria-label="全局搜索密码条目"
          />
        </div>
        <div className="topbar-actions">
          <AutoLockTimer idleSeconds={idleSeconds} onLocked={onLocked} />
          <button
            type="button"
            className="icon-button"
            onClick={() => setThemeOpen(true)}
            title="页面风格"
            aria-label="页面风格"
          >
            <PaletteIcon size={17} />
          </button>
          <button type="button" className="btn ghost small" onClick={() => setBackupOpen(true)}>
            <DownloadIcon size={16} />
            备份
          </button>
          <button type="button" className="btn ghost small" onClick={() => setSettingsOpen(true)}>
            <SettingsIcon size={16} />
            设置
          </button>
        </div>
      </header>

      {compact ? (
        <div className="compact-bar" ref={menuRef}>
          <button
            type="button"
            className="compact-menu-btn"
            onClick={() => setMenuOpen((value) => !value)}
            aria-haspopup="menu"
            aria-expanded={menuOpen}
          >
            <MenuIcon size={17} />
            <span>{PANE_ITEMS.find((item) => item.id === pane)?.label}</span>
          </button>
          {menuOpen ? (
            <div className="compact-menu" role="menu">
              {PANE_ITEMS.map((item) => (
                <button
                  key={item.id}
                  type="button"
                  role="menuitemradio"
                  aria-checked={pane === item.id}
                  className={`compact-menu-item ${pane === item.id ? 'active' : ''}`}
                  onClick={() => {
                    setPane(item.id)
                    setMenuOpen(false)
                  }}
                >
                  {item.label}
                </button>
              ))}
            </div>
          ) : null}
        </div>
      ) : null}

      <main className={`workspace ${compact ? 'compact' : ''}`} data-pane={pane}>
        <Sidebar
          snapshot={snapshot}
          selected={activeCategory}
          total={snapshot.entries.length}
          counts={counts}
          onSelect={(name) => {
            setSelectedCategory(name)
            setSelectedEntryId(null)
            setSearch('')
            if (compact) {
              setPane('list')
            }
          }}
          onSnapshot={setSnapshot}
          onError={handleError}
          onManage={() => setManageOpen(true)}
          onDonate={() => setDonateOpen(true)}
          onLock={() => void lockVault()}
        />
        <EntryList
          entries={filtered}
          snapshot={snapshot}
          selectedId={currentEntry?.id ?? null}
          filterLabel={search.trim() ? '搜索结果' : activeCategory ?? '全部条目'}
          onSelect={(id) => {
            setSelectedEntryId(id)
            if (compact) {
              setPane('detail')
            }
          }}
          onAdd={() => setFormTarget('new')}
        />
        <EntryDetail
          key={currentEntry?.id ?? 'empty'}
          entry={currentEntry}
          snapshot={snapshot}
          onEdit={(entry) => setFormTarget(entry)}
          onDelete={setDeleteEntry}
          onToast={showToast}
        />
      </main>

      {compact ? (
        <div className="compact-foot">
          <button type="button" className="btn ghost small" onClick={() => setManageOpen(true)}>
            <SettingsIcon size={15} />
            分类管理
          </button>
          <button type="button" className="btn ghost small" onClick={() => setDonateOpen(true)}>
            <GiftIcon size={15} />
            打赏
          </button>
          <button type="button" className="btn lock small" onClick={() => void lockVault()}>
            <LockIcon size={15} />
            锁定仓库
          </button>
        </div>
      ) : null}

      {formTarget ? (
        <EntryFormModal
          snapshot={snapshot}
          entry={formTarget === 'new' ? null : formTarget}
          onClose={() => setFormTarget(null)}
          onSaved={onEntrySaved}
          onError={handleError}
        />
      ) : null}

      {settingsOpen ? (
        <SettingsModal
          snapshot={snapshot}
          zoom={zoom}
          onClose={() => setSettingsOpen(false)}
          onSaved={onSettingsSaved}
          onError={handleError}
          onZoom={setZoom}
          onPreviewFont={previewFont}
        />
      ) : null}

      {themeOpen ? (
        <ThemePicker current={theme} onSelect={setTheme} onClose={() => setThemeOpen(false)} />
      ) : null}

      {donateOpen ? <DonateModal onClose={() => setDonateOpen(false)} /> : null}

      {manageOpen ? (
        <CategoryManager
          snapshot={snapshot}
          counts={counts}
          onSnapshot={setSnapshot}
          onClose={() => setManageOpen(false)}
          onError={handleError}
        />
      ) : null}

      {backupOpen ? (
        <ConfirmDialog
          title="备份仓库"
          message={`将生成备份文件 ${backupName()}，同一天多次备份会覆盖当日备份文件。继续备份？`}
          confirmText="开始备份"
          onConfirm={() => void backup()}
          onCancel={() => setBackupOpen(false)}
        />
      ) : null}

      {deleteEntry ? (
        <ConfirmDialog
          title="删除密码条目"
          message={`确认删除“${deleteEntry.title}”？该操作不可撤销。`}
          confirmText="删除"
          danger
          onConfirm={() => void confirmDeleteEntry()}
          onCancel={() => setDeleteEntry(null)}
        />
      ) : null}

      {toast ? <Toast message={toast.message} kind={toast.kind} /> : null}
    </div>
  )
}

/** 生成当天的备份文件名，与后端保持一致。 */
function backupName(): string {
  const now = new Date()
  const month = String(now.getMonth() + 1).padStart(2, '0')
  const day = String(now.getDate()).padStart(2, '0')
  return `vault.spm.${now.getFullYear()}${month}${day}`
}
