import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { categoryColor } from '../lib/format'
import { CloseIcon, PencilIcon, PlusIcon, TrashIcon } from './Icons'

const SYSTEM_CATEGORY = '未分类'

type Props = {
  categories: string[]
  counts: Map<string, number>
  onClose: () => void
  onAdd: (name: string) => Promise<void>
  onRename: (from: string, to: string) => Promise<void>
  onDelete: (name: string) => Promise<void>
}

export function CategoryManager({ categories, counts, onClose, onAdd, onRename, onDelete }: Props) {
  const [name, setName] = useState('')
  const [editing, setEditing] = useState('')
  const [draft, setDraft] = useState('')
  const [deleting, setDeleting] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)
  const closeRef = useRef(onClose)
  closeRef.current = onClose

  useEffect(() => {
    inputRef.current?.focus()
  }, [])

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeRef.current()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  async function run(task: () => Promise<void>) {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      await task()
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作失败')
    } finally {
      setBusy(false)
    }
  }

  function add(event: FormEvent) {
    event.preventDefault()
    const value = name.trim()
    if (!value) {
      setError('请输入分类名称')
      return
    }
    void run(async () => {
      await onAdd(value)
      setName('')
      inputRef.current?.focus()
    })
  }

  function startRename(from: string) {
    setEditing(from)
    setDraft(from)
    setDeleting('')
    setError('')
  }

  function commitRename() {
    const target = draft.trim()
    if (!target) {
      setError('请输入分类名称')
      return
    }
    if (target === editing) {
      setEditing('')
      return
    }
    const from = editing
    void run(async () => {
      await onRename(from, target)
      setEditing('')
    })
  }

  function confirmDelete(target: string) {
    void run(async () => {
      await onDelete(target)
      setDeleting('')
    })
  }

  return (
    <div
      className="modal-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div className="modal cat-manage" role="dialog" aria-modal="true" aria-labelledby="category-title">
        <header className="modal-head">
          <div>
            <span className="eyebrow">分类管理</span>
            <h2 id="category-title">维护分类</h2>
          </div>
          <button type="button" className="icon-btn ghost" onClick={onClose} aria-label="关闭">
            <CloseIcon size={18} />
          </button>
        </header>

        <form className="catm-add" onSubmit={add}>
          <input
            ref={inputRef}
            value={name}
            onChange={(event) => {
              setName(event.target.value)
              setError('')
            }}
            maxLength={60}
            placeholder="新分类名称，例如：游戏"
            disabled={busy}
          />
          <button type="submit" className="btn primary" disabled={busy || !name.trim()}>
            <PlusIcon size={15} />
            添加
          </button>
        </form>

        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}

        <ul className="catm-list">
          {categories.map((item) => {
            const system = item === SYSTEM_CATEGORY
            const count = counts.get(item) ?? 0
            return (
              <li key={item} className="catm-row">
                <i className="dot" style={{ background: categoryColor(item) }} />
                {editing === item ? (
                  <input
                    className="catm-edit"
                    value={draft}
                    onChange={(event) => setDraft(event.target.value)}
                    maxLength={60}
                    autoFocus
                    onKeyDown={(event) => {
                      if (event.key === 'Enter') {
                        event.preventDefault()
                        commitRename()
                      }
                    }}
                  />
                ) : (
                  <span className="catm-name">
                    {item}
                    {system && <em>系统</em>}
                  </span>
                )}
                <span className="catm-count">{count} 条</span>
                <div className="catm-actions">
                  {editing === item ? (
                    <>
                      <button type="button" className="btn ghost small" onClick={() => setEditing('')} disabled={busy}>
                        取消
                      </button>
                      <button type="button" className="btn primary small" onClick={commitRename} disabled={busy}>
                        保存
                      </button>
                    </>
                  ) : deleting === item ? (
                    <>
                      <span className="catm-warn">条目将移至未分类</span>
                      <button type="button" className="btn ghost small" onClick={() => setDeleting('')} disabled={busy}>
                        取消
                      </button>
                      <button type="button" className="btn danger small" onClick={() => confirmDelete(item)} disabled={busy}>
                        确认
                      </button>
                    </>
                  ) : system ? null : (
                    <>
                      <button
                        type="button"
                        className="icon-btn"
                        onClick={() => startRename(item)}
                        aria-label={`重命名分类 ${item}`}
                      >
                        <PencilIcon size={15} />
                      </button>
                      <button
                        type="button"
                        className="icon-btn"
                        onClick={() => {
                          setDeleting(item)
                          setEditing('')
                          setError('')
                        }}
                        aria-label={`删除分类 ${item}`}
                      >
                        <TrashIcon size={15} />
                      </button>
                    </>
                  )}
                </div>
              </li>
            )
          })}
        </ul>

        <footer className="modal-foot">
          <span className="modal-hint">分类与条目一同加密保存在本地</span>
          <div className="modal-actions">
            <button type="button" className="btn ghost" onClick={onClose}>
              完成
            </button>
          </div>
        </footer>
      </div>
    </div>
  )
}
