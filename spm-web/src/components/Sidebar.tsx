import { useEffect, useRef, useState, type DragEvent } from 'react'
import { client } from '../api/client'
import type { Snapshot } from '../types'
import { GiftIcon, GripIcon, LockIcon, SettingsIcon } from './Icons'

interface SidebarProps {
  snapshot: Snapshot
  selected: string | null
  total: number
  counts: Record<string, number>
  onSelect: (category: string | null) => void
  onSnapshot: (snapshot: Snapshot) => void
  onError: (message: string) => void
  onManage: () => void
  onDonate: () => void
  onLock: () => void
}

const FALLBACK_COLOR = '#64748B'

/** 分类侧边栏：展示条目数量、拖拽排序、颜色与底部操作区。 */
export function Sidebar({
  snapshot,
  selected,
  total,
  counts,
  onSelect,
  onSnapshot,
  onError,
  onManage,
  onDonate,
  onLock,
}: SidebarProps) {
  const [dragIndex, setDragIndex] = useState<number | null>(null)
  const [overIndex, setOverIndex] = useState<number | null>(null)
  // draft 保存取色器当前选中的颜色，避免等待后端返回期间取色器回跳到旧值。
  const [draft, setDraft] = useState<{ name: string; color: string } | null>(null)
  const colorTimers = useRef<Record<string, number>>({})

  const reorderable = snapshot.categories.filter((name) => name !== snapshot.uncategory)

  useEffect(() => {
    const timers = colorTimers.current
    return () => {
      Object.values(timers).forEach((timer) => window.clearTimeout(timer))
    }
  }, [])

  /** 切换分类时丢弃上一次的取色草稿，取色器只对当前选中分类生效。 */
  function selectCategory(name: string | null) {
    setDraft(null)
    onSelect(name)
  }

  function colorOf(name: string): string {
    if (draft && draft.name === name) {
      return draft.color
    }
    return snapshot.category_colors[name] ?? FALLBACK_COLOR
  }

  async function applyColor(name: string, color: string) {
    try {
      const next = await client.setCategoryColor(name, color)
      onSnapshot(next)
    } catch (error) {
      setDraft((current) => (current && current.name === name ? null : current))
      onError(error instanceof Error ? error.message : '修改分类颜色失败')
    }
  }

  function changeColor(name: string, color: string) {
    setDraft({ name, color })
    const timer = colorTimers.current[name]
    if (timer) {
      window.clearTimeout(timer)
    }
    colorTimers.current[name] = window.setTimeout(() => {
      void applyColor(name, color)
    }, 260)
  }

  async function dropAt(target: number) {
    if (dragIndex === null || dragIndex === target) {
      setDragIndex(null)
      setOverIndex(null)
      return
    }
    const next = [...reorderable]
    const [moved] = next.splice(dragIndex, 1)
    next.splice(target, 0, moved)
    setDragIndex(null)
    setOverIndex(null)
    if (next.join('\u0000') === reorderable.join('\u0000')) {
      return
    }
    try {
      const updated = await client.reorderCategories(next)
      onSnapshot(updated)
    } catch (error) {
      onError(error instanceof Error ? error.message : '调整分类顺序失败')
    }
  }

  // 选中分类时显示取色器，未选中时只显示色点，让选择与取色器的联动一目了然。
  function renderSwatch(name: string) {
    if (selected !== name) {
      return (
        <span className="category-swatch">
          <span className="color-dot" style={{ background: colorOf(name) }} />
        </span>
      )
    }
    return (
      <span className="category-swatch">
        <input
          type="color"
          className="color-picker"
          value={colorOf(name)}
          onChange={(event) => changeColor(name, event.target.value)}
          title={`修改“${name}”的颜色`}
          aria-label={`修改“${name}”的颜色`}
        />
      </span>
    )
  }

  return (
    <aside className="sidebar">
      <div className="sidebar-head">
        <h2 className="sidebar-title">密码分类</h2>
        {/* <span className="sidebar-total">{total}</span> */}
        <button type="button" className="category-manage" onClick={onManage}>
          <SettingsIcon size={14} />
          <span>分类管理</span>
        </button>
      </div>

      <button
        type="button"
        className={`category-item all ${selected === null ? 'active' : ''}`}
        onClick={() => selectCategory(null)}
      >
        <span className="category-dot" style={{ background: 'linear-gradient(135deg,var(--accent-3),var(--accent-2))' }} />
        <span className="category-name">全部条目</span>
        <span className="category-count">{total}</span>
      </button>

      <div className="category-list">
        {reorderable.map((name, index) => (
          <div
            key={name}
            className={`category-row ${selected === name ? 'active' : ''} ${
              overIndex === index && dragIndex !== null ? 'drag-over' : ''
            } ${dragIndex === index ? 'dragging' : ''}`}
            onDragOver={(event: DragEvent<HTMLDivElement>) => {
              event.preventDefault()
              setOverIndex(index)
            }}
            onDragLeave={() => setOverIndex((value) => (value === index ? null : value))}
            onDrop={(event) => {
              event.preventDefault()
              void dropAt(index)
            }}
          >
            <span
              className="drag-handle"
              title="拖拽调整分类顺序"
              draggable
              onDragStart={(event: DragEvent<HTMLSpanElement>) => {
                setDragIndex(index)
                event.dataTransfer.effectAllowed = 'move'
                event.dataTransfer.setData('text/plain', name)
                const row = event.currentTarget.closest('.category-row')
                if (row) {
                  event.dataTransfer.setDragImage(row, 16, 16)
                }
              }}
              onDragEnd={() => {
                setDragIndex(null)
                setOverIndex(null)
              }}
            >
              <GripIcon />
            </span>
            {renderSwatch(name)}
            <button type="button" className="category-main" onClick={() => selectCategory(selected === name ? null : name)}>
              <span className="category-name">{name}</span>
              <span className="category-count">{counts[name] ?? 0}</span>
            </button>
          </div>
        ))}

        <div className={`category-row fixed ${selected === snapshot.uncategory ? 'active' : ''}`}>
          <span className="drag-handle locked" aria-hidden="true">
            <GripIcon />
          </span>
          {renderSwatch(snapshot.uncategory)}
          <button
            type="button"
            className="category-main"
            onClick={() => selectCategory(selected === snapshot.uncategory ? null : snapshot.uncategory)}
          >
            <span className="category-name">{snapshot.uncategory}</span>
            <span className="category-count">{counts[snapshot.uncategory] ?? 0}</span>
          </button>
        </div>
      </div>

      <div className="sidebar-foot">
        <button type="button" className="donate-strip" onClick={onDonate}>
          <GiftIcon size={14} />
          支持开源 · 自愿打赏
        </button>
        <button type="button" className="btn lock block" onClick={onLock}>
          <LockIcon size={15} />
          锁定仓库
        </button>
        <p className="sidebar-note">密钥仅驻留内存</p>
      </div>
    </aside>
  )
}
