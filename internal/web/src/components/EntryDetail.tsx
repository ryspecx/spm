import { useState } from 'react'
import type { Entry } from '../types'
import { categoryColor, formatDateTime } from '../lib/format'
import { CopyIcon, EyeIcon, EyeOffIcon, PencilIcon, TrashIcon } from './Icons'

type Props = {
  entry: Entry
  onEdit: () => void
  onDelete: () => void
  onCopy: (label: string, value: string) => void
}

export function EntryDetail({ entry, onEdit, onDelete, onCopy }: Props) {
  const [reveal, setReveal] = useState(false)
  const [confirming, setConfirming] = useState(false)

  return (
    <article className="detail">
      <header className="detail-head">
        <div className="detail-title">
          <span className="chip" style={{ color: categoryColor(entry.category) }}>
            <i style={{ background: categoryColor(entry.category) }} />
            {entry.category}
          </span>
          <h2>{entry.title}</h2>
        </div>
        <div className="detail-actions">
          <button type="button" className="btn ghost small" onClick={onEdit}>
            <PencilIcon size={15} />
            编辑
          </button>
          <button type="button" className="btn ghost small danger" onClick={() => setConfirming(true)}>
            <TrashIcon size={15} />
            删除
          </button>
        </div>
      </header>

      {confirming && (
        <div className="confirm" role="alertdialog" aria-label="确认删除">
          <span>删除「{entry.title}」后将无法恢复。</span>
          <div>
            <button type="button" className="btn ghost small" onClick={() => setConfirming(false)}>
              取消
            </button>
            <button type="button" className="btn danger small" onClick={onDelete}>
              确认删除
            </button>
          </div>
        </div>
      )}

      <dl className="fields">
        <Field label="账号" value={entry.username} onCopy={onCopy} />
        <div className="field-row">
          <dt>口令</dt>
          <dd>
            <span className={reveal ? 'value mono' : 'value mono secret'}>
              {entry.password ? (reveal ? entry.password : '•'.repeat(Math.min(entry.password.length, 24))) : '—'}
            </span>
          </dd>
          <div className="field-tools">
            <button
              type="button"
              className="icon-btn"
              onClick={() => setReveal((v) => !v)}
              aria-label={reveal ? '隐藏口令' : '显示口令'}
              disabled={!entry.password}
            >
              {reveal ? <EyeOffIcon size={16} /> : <EyeIcon size={16} />}
            </button>
            <button
              type="button"
              className="icon-btn"
              onClick={() => onCopy('口令', entry.password)}
              aria-label="复制口令"
              disabled={!entry.password}
            >
              <CopyIcon size={16} />
            </button>
          </div>
        </div>
        <Field label="绑定邮箱" value={entry.email} onCopy={onCopy} mono />
        <Field label="绑定手机" value={entry.phone} onCopy={onCopy} mono />
      </dl>

      <section className="notes">
        <h3>备注</h3>
        <p>{entry.notes || '暂无备注。'}</p>
      </section>

      <footer className="detail-meta">
        <span>创建于 {formatDateTime(entry.createdAt)}</span>
        <span>更新于 {formatDateTime(entry.updatedAt)}</span>
      </footer>
    </article>
  )
}

type FieldProps = {
  label: string
  value: string
  mono?: boolean
  onCopy: (label: string, value: string) => void
}

function Field({ label, value, mono, onCopy }: FieldProps) {
  return (
    <div className="field-row">
      <dt>{label}</dt>
      <dd>
        <span className={mono ? 'value mono' : 'value'}>{value || '—'}</span>
      </dd>
      <div className="field-tools">
        <button
          type="button"
          className="icon-btn"
          onClick={() => onCopy(label, value)}
          aria-label={`复制${label}`}
          disabled={!value}
        >
          <CopyIcon size={16} />
        </button>
      </div>
    </div>
  )
}
