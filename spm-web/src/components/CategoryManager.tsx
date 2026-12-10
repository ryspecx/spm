import { useEffect, useRef, useState, type FormEvent } from 'react'
import { client } from '../api/client'
import type { Snapshot } from '../types'
import { PlusIcon, TrashIcon } from './Icons'
import { Modal } from './Modal'

interface CategoryManagerProps {
  snapshot: Snapshot
  counts: Record<string, number>
  onSnapshot: (snapshot: Snapshot) => void
  onClose: () => void
  onError: (message: string) => void
}

const FALLBACK_COLOR = '#64748B'

/** 分类管理对话框：新增、删除与配色，均即时加密保存。 */
export function CategoryManager({ snapshot, counts, onSnapshot, onClose, onError }: CategoryManagerProps) {
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [deleting, setDeleting] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [draft, setDraft] = useState<{ name: string; color: string } | null>(null)
  const colorTimers = useRef<Record<string, number>>({})
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    inputRef.current?.focus()
  }, [])

  useEffect(() => {
    const timers = colorTimers.current
    return () => {
      Object.values(timers).forEach((timer) => window.clearTimeout(timer))
    }
  }, [])

  function colorOf(item: string): string {
    if (draft && draft.name === item) {
      return draft.color
    }
    return snapshot.category_colors[item] ?? FALLBACK_COLOR
  }

  async function addCategory(event: FormEvent) {
    event.preventDefault()
    const value = name.trim()
    if (!value) {
      setError('请输入分类名称')
      return
    }
    setBusy(true)
    setError('')
    try {
      onSnapshot(await client.addCategory(value))
      setName('')
      inputRef.current?.focus()
    } catch (err) {
      setError(err instanceof Error ? err.message : '新增分类失败')
    } finally {
      setBusy(false)
    }
  }

  async function removeCategory(item: string) {
    setBusy(true)
    setError('')
    try {
      onSnapshot(await client.deleteCategory(item))
      setDeleting(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除分类失败')
      onError(err instanceof Error ? err.message : '删除分类失败')
    } finally {
      setBusy(false)
    }
  }

  function changeColor(item: string, color: string) {
    setDraft({ name: item, color })
    const timer = colorTimers.current[item]
    if (timer) {
      window.clearTimeout(timer)
    }
    colorTimers.current[item] = window.setTimeout(() => {
      void (async () => {
        try {
          onSnapshot(await client.setCategoryColor(item, color))
        } catch (err) {
          setDraft((current) => (current && current.name === item ? null : current))
          setError(err instanceof Error ? err.message : '修改分类颜色失败')
        }
      })()
    }, 260)
  }

  return (
    <Modal
      title="分类管理"
      subtitle="新增、删除与配色会立即加密保存到本地仓库"
      onClose={onClose}
      width={560}
      footer={
        <>
          <span className="modal-hint">分类与条目一同加密保存在本地</span>
          <button type="button" className="btn ghost" onClick={onClose}>
            完成
          </button>
        </>
      }
    >
      <form className="catm-add" onSubmit={addCategory}>
        <input
          ref={inputRef}
          value={name}
          onChange={(event) => {
            setName(event.target.value)
            setError('')
          }}
          maxLength={32}
          placeholder="新分类名称，例如：游戏"
          aria-label="新分类名称"
          disabled={busy}
        />
        <button type="submit" className="btn primary" disabled={busy || !name.trim()}>
          <PlusIcon size={15} />
          添加
        </button>
      </form>

      {error ? (
        <p className="form-error" role="alert">
          {error}
        </p>
      ) : null}

      <ul className="catm-list">
        {snapshot.categories.map((item) => {
          const system = item === snapshot.uncategory
          return (
            <li key={item} className="catm-row">
              <input
                type="color"
                className="color-picker"
                value={colorOf(item)}
                onChange={(event) => changeColor(item, event.target.value)}
                title={`修改“${item}”的颜色`}
                aria-label={`修改“${item}”的颜色`}
              />
              <span className="catm-name">
                {item}
                {system ? <em>系统</em> : null}
              </span>
              <span className="catm-count">{counts[item] ?? 0} 条</span>
              <div className="catm-actions">
                {system ? null : deleting === item ? (
                  <>
                    <span className="catm-warn">条目将移至{snapshot.uncategory}</span>
                    <button type="button" className="btn ghost small" onClick={() => setDeleting(null)} disabled={busy}>
                      取消
                    </button>
                    <button
                      type="button"
                      className="btn danger small"
                      onClick={() => void removeCategory(item)}
                      disabled={busy}
                    >
                      确认
                    </button>
                  </>
                ) : (
                  <button
                    type="button"
                    className="icon-button tiny"
                    title="删除分类"
                    aria-label={`删除分类 ${item}`}
                    onClick={() => {
                      setDeleting(item)
                      setError('')
                    }}
                  >
                    <TrashIcon size={14} />
                  </button>
                )}
              </div>
            </li>
          )
        })}
      </ul>
    </Modal>
  )
}
