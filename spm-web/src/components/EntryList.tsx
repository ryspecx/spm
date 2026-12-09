import type { EntryView, Snapshot } from '../types'
import { PlusIcon } from './Icons'

interface EntryListProps {
  entries: EntryView[]
  snapshot: Snapshot
  selectedId: string | null
  filterLabel: string
  onSelect: (id: string) => void
  onAdd: () => void
}

/** 密码条目列表。 */
export function EntryList({
  entries,
  snapshot,
  selectedId,
  filterLabel,
  onSelect,
  onAdd,
}: EntryListProps) {
  return (
    <section className="entry-list">
      <div className="entry-list-head">
        <div>
          <h2>{filterLabel}</h2>
          <p>{entries.length} 个条目</p>
        </div>
        <button type="button" className="btn primary small add-entry" onClick={onAdd}>
          <PlusIcon size={14} />
          新增
        </button>
      </div>

      <div className="entry-items">
        {entries.map((entry) => (
          <button
            key={entry.id}
            type="button"
            className={`entry-item ${entry.id === selectedId ? 'active' : ''}`}
            onClick={() => onSelect(entry.id)}
          >
            <span
              className="entry-accent"
              style={{ background: snapshot.category_colors[entry.category] ?? '#64748b' }}
            />
            <span className="entry-main">
              <span className="entry-title">{entry.title}</span>
              <span className="entry-account">{entry.account}</span>
            </span>
            <span
              className="entry-category"
              style={{
                color: snapshot.category_colors[entry.category] ?? '#94a3b8',
                borderColor: `${snapshot.category_colors[entry.category] ?? '#64748b'}55`,
              }}
            >
              {entry.category}
            </span>
          </button>
        ))}
        {entries.length === 0 ? (
          <div className="empty-list">
            <p>暂无密码条目</p>
            <button type="button" className="btn ghost small" onClick={onAdd}>
              创建第一条密码
            </button>
          </div>
        ) : null}
      </div>
    </section>
  )
}
