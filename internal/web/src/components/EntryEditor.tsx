import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import type { Entry, EntryInput } from '../types'
import { api } from '../api'
import { generatePassword } from '../lib/password'
import { CloseIcon, EyeIcon, EyeOffIcon } from './Icons'

type Props = {
  entry: Entry | null
  categories: string[]
  onClose: () => void
  onSave: (input: EntryInput) => Promise<void>
  onError: (err: unknown) => void
}

type Draft = EntryInput

const EMPTY: Draft = {
  title: '',
  category: '',
  username: '',
  password: '',
  email: '',
  phone: '',
  notes: '',
}

export function EntryEditor({ entry, categories, onClose, onSave, onError }: Props) {
  const [draft, setDraft] = useState<Draft>(() =>
    entry
      ? {
          title: entry.title,
          category: entry.category === '未分类' ? '' : entry.category,
          username: entry.username,
          password: '',
          email: entry.email,
          phone: entry.phone,
          notes: '',
        }
      : EMPTY,
  )
  const [reveal, setReveal] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [pwLoaded, setPwLoaded] = useState(false)
  // 编辑已有条目时备注不在列表里，需按需拉取后预填；未就绪前禁止保存，避免空备注覆盖原值。
  const [notesReady, setNotesReady] = useState(() => !entry)
  const titleRef = useRef<HTMLInputElement>(null)
  const closeRef = useRef(onClose)
  closeRef.current = onClose

  // 只在挂载时聚焦一次，避免父组件重渲染时抢占输入光标
  useEffect(() => {
    titleRef.current?.focus()
  }, [])

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeRef.current()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    if (!entry) return
    let active = true
    api
      .fetchNotes(entry.id)
      .then((n) => {
        if (!active) return
        setDraft((prev) => ({ ...prev, notes: n }))
        setNotesReady(true)
      })
      .catch((err) => {
        if (!active) return
        onError(err)
      })
    return () => {
      active = false
    }
  }, [entry, onError])

  const update = (key: keyof Draft) => (event: { target: { value: string } }) => {
    setDraft((prev) => ({ ...prev, [key]: event.target.value }))
    setError('')
  }

  function fillGenerated() {
    const next = generatePassword(20)
    setDraft((prev) => ({ ...prev, password: next }))
    setPwLoaded(true)
    setReveal(true)
  }

  // 编辑时口令不在列表里，只有点击“可见”才按需拉取；未拉取直接保存则保留原口令。
  async function toggleReveal() {
    if (!reveal && entry && !pwLoaded && draft.password === '') {
      setBusy(true)
      try {
        const pw = await api.fetchPassword(entry.id)
        setDraft((prev) => ({ ...prev, password: pw }))
        setPwLoaded(true)
      } catch (err) {
        onError(err)
        setBusy(false)
        return
      }
      setBusy(false)
    }
    setReveal((v) => !v)
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (busy) return
    if (entry && !notesReady) return
    if (!draft.title.trim()) {
      setError('请填写标题')
      titleRef.current?.focus()
      return
    }
    setBusy(true)
    setError('')
    try {
      await onSave(draft)
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
      setBusy(false)
    }
  }

  return (
    <div
      className="modal-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <form className="modal" role="dialog" aria-modal="true" aria-labelledby="editor-title" onSubmit={submit}>
        <header className="modal-head">
          <div>
            <span className="eyebrow">{entry ? '编辑条目' : '新建条目'}</span>
            <h2 id="editor-title">{entry ? entry.title : '添加密码记录'}</h2>
          </div>
          <button type="button" className="icon-btn ghost" onClick={onClose} aria-label="关闭">
            <CloseIcon size={18} />
          </button>
        </header>

        <div className="editor-grid">
          <label className="field">
            <span className="field-label">
              标题 <i className="req">*</i>
            </span>
            <input
              ref={titleRef}
              value={draft.title}
              onChange={update('title')}
              maxLength={200}
              placeholder="例如：GitHub"
            />
          </label>

          <label className="field">
            <span className="field-label">分类</span>
            <input
              value={draft.category}
              onChange={update('category')}
              maxLength={60}
              placeholder="邮箱 / 金融 / 网站…"
              list="spm-categories"
            />
            <datalist id="spm-categories">
              {categories.map((name) => (
                <option key={name} value={name} />
              ))}
            </datalist>
          </label>

          <label className="field">
            <span className="field-label">账号</span>
            <input
              value={draft.username}
              onChange={update('username')}
              maxLength={200}
              placeholder="登录名 / 用户名"
              autoComplete="off"
              spellCheck={false}
            />
          </label>

          <label className="field">
            <span className="field-label">绑定邮箱</span>
            <input
              value={draft.email}
              onChange={update('email')}
              maxLength={254}
              placeholder="name@example.com"
              inputMode="email"
              autoComplete="off"
              spellCheck={false}
            />
          </label>

          <label className="field">
            <span className="field-label">绑定手机</span>
            <input
              value={draft.phone}
              onChange={update('phone')}
              maxLength={40}
              placeholder="+86 138…"
              inputMode="tel"
              autoComplete="off"
            />
          </label>

          <label className="field">
            <span className="field-label">口令</span>
            <div className="input-group">
              <input
                className="mono"
                type={reveal ? 'text' : 'password'}
                value={draft.password}
                onChange={update('password')}
                maxLength={512}
                placeholder={entry ? '留空表示不变更' : '留空表示暂不记录'}
                autoComplete="new-password"
                spellCheck={false}
              />
              <button
                type="button"
                className="icon-btn"
                onClick={() => void toggleReveal()}
                aria-label={reveal ? '隐藏口令' : '显示口令'}
                disabled={busy}
              >
                {reveal ? <EyeOffIcon size={16} /> : <EyeIcon size={16} />}
              </button>
              <button type="button" className="text-btn" onClick={fillGenerated}>
                生成
              </button>
            </div>
          </label>

          <label className="field wide">
            <span className="field-label">备注</span>
            <textarea
              value={draft.notes}
              onChange={update('notes')}
              maxLength={8000}
              rows={4}
              disabled={!!entry && !notesReady}
              placeholder={entry && !notesReady ? '正在加载备注…' : '安全问题、恢复码、备用联系方式…'}
            />
          </label>
        </div>

        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}

        <footer className="modal-foot">
          <span className="modal-hint">保存后立即重新加密写入磁盘</span>
          <div className="modal-actions">
            <button type="button" className="btn ghost" onClick={onClose} disabled={busy}>
              取消
            </button>
            <button type="submit" className="btn primary" disabled={busy || (!!entry && !notesReady)}>
              {busy ? '保存中…' : '保存条目'}
            </button>
          </div>
        </footer>
      </form>
    </div>
  )
}
