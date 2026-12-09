import { useEffect, useRef, useState } from 'react'
import { client } from '../api/client'
import type { EntryView, SecretField, Snapshot } from '../types'
import { CopyIcon, EditIcon, EyeIcon, EyeOffIcon, LockIcon, TrashIcon } from './Icons'

interface EntryDetailProps {
  entry: EntryView | null
  snapshot: Snapshot
  onEdit: (entry: EntryView) => void
  onDelete: (entry: EntryView) => void
  onToast: (message: string, kind?: 'info' | 'error') => void
}

/** 密码条目详情：查看、复制、编辑与删除。 */
export function EntryDetail({ entry, snapshot, onEdit, onDelete, onToast }: EntryDetailProps) {
  const [password, setPassword] = useState<string | null>(null)
  const [note, setNote] = useState<string | null>(null)
  const [loading, setLoading] = useState<SecretField | null>(null)
  // hideAt 记录各字段明文自动隐藏的截止时间戳，now 每 500ms 刷新以驱动倒计时展示。
  const [hideAt, setHideAt] = useState<Record<SecretField, number>>({ password: 0, note: 0 })
  const [now, setNow] = useState(() => Date.now())
  const timers = useRef<Record<SecretField, number | null>>({ password: null, note: null })
  const entryIdRef = useRef<string | null>(null)

  const cacheExpire = snapshot.settings.cache_expire_seconds
  const autoHide = Math.max(snapshot.settings.auto_hide_seconds, 1)
  const clipTimeout = snapshot.settings.clip_timeout_seconds
  const counting = hideAt.password > 0 || hideAt.note > 0

  function clearTimers() {
    for (const field of ['password', 'note'] as SecretField[]) {
      const timer = timers.current[field]
      if (timer !== null) {
        window.clearTimeout(timer)
        timers.current[field] = null
      }
    }
  }

  // 切换条目时清除前端明文、倒计时与定时器，并清理后端缓存。
  useEffect(() => {
    const previousId = entryIdRef.current
    entryIdRef.current = entry?.id ?? null
    setPassword(null)
    setNote(null)
    setLoading(null)
    clearTimers()
    setHideAt({ password: 0, note: 0 })
    if (previousId) {
      void client.hide(previousId, 'password').catch(() => undefined)
      void client.hide(previousId, 'note').catch(() => undefined)
    }
    return clearTimers
  }, [entry?.id])

  // 只在存在待自动隐藏的字段时启动计时，用于刷新倒计时剩余秒数。
  useEffect(() => {
    if (!counting) {
      return
    }
    setNow(Date.now())
    const timer = window.setInterval(() => setNow(Date.now()), 500)
    return () => window.clearInterval(timer)
  }, [counting])

  if (!entry) {
    return (
      <section className="entry-detail empty">
        <div className="detail-empty">
          <LockIcon size={30} />
          <h2>选择一个密码条目</h2>
          <p>从左侧列表中选择条目，或新增一条密码记录。</p>
        </div>
      </section>
    )
  }

  const entryId = entry.id

  // secondsLeft 计算字段明文自动隐藏的剩余秒数。
  function secondsLeft(field: SecretField): number {
    return hideAt[field] > 0 ? Math.max(0, Math.ceil((hideAt[field] - now) / 1000)) : 0
  }

  function scheduleHide(field: SecretField, seconds: number) {
    const existing = timers.current[field]
    if (existing !== null) {
      window.clearTimeout(existing)
    }
    setNow(Date.now())
    setHideAt((prev) => ({ ...prev, [field]: Date.now() + seconds * 1000 }))
    timers.current[field] = window.setTimeout(() => {
      timers.current[field] = null
      void hideField(field, true)
    }, seconds * 1000)
  }

  async function revealField(field: SecretField) {
    setLoading(field)
    try {
      const result = await client.reveal(entryId, field)
      if (field === 'password') {
        setPassword(result.value)
      } else {
        setNote(result.value)
      }
      scheduleHide(field, autoHide)
    } catch (error) {
      onToast(error instanceof Error ? error.message : '查看失败', 'error')
    } finally {
      setLoading(null)
    }
  }

  async function hideField(field: SecretField, auto = false) {
    const timer = timers.current[field]
    if (timer !== null) {
      window.clearTimeout(timer)
      timers.current[field] = null
    }
    setHideAt((prev) => ({ ...prev, [field]: 0 }))
    if (field === 'password') {
      setPassword(null)
    } else {
      setNote(null)
    }
    if (auto) {
      onToast(`${field === 'password' ? '密码' : '备注'}已自动隐藏`)
    }
    try {
      await client.hide(entryId, field)
    } catch {
      // 缓存会在后端自动过期，忽略清理失败。
    }
  }

  async function copyText(value: string, label: string) {
    try {
      await navigator.clipboard.writeText(value)
    } catch {
      onToast('复制失败，请检查浏览器剪贴板权限', 'error')
      return
    }
    if (clipTimeout > 0) {
      onToast(`${label}已复制，将在 ${clipTimeout} 秒后自动清除剪贴板`)
      window.setTimeout(() => {
        void clearClipboard(value)
      }, clipTimeout * 1000)
    } else {
      onToast(`${label}已复制到剪贴板`)
    }
  }

  async function clearClipboard(expected: string) {
    try {
      const current = await navigator.clipboard.readText()
      if (current === expected) {
        await navigator.clipboard.writeText('')
      }
    } catch {
      // 无读取权限时无法确认内容，避免误清除其他数据。
    }
  }

  const createdAt = formatTime(entry.created_at)
  const updatedAt = formatTime(entry.updated_at)

  return (
    <section className="entry-detail">
      <header className="detail-head">
        <div className="detail-title">
          <span
            className="detail-badge"
            style={{
              background: `${snapshot.category_colors[entry.category] ?? '#64748b'}22`,
              color: snapshot.category_colors[entry.category] ?? '#cbd5e1',
              borderColor: `${snapshot.category_colors[entry.category] ?? '#64748b'}55`,
            }}
          >
            {entry.category}
          </span>
          <h2>{entry.title}</h2>
          <p className="detail-sub">更新于 {updatedAt}</p>
        </div>
        <div className="detail-actions">
          <button type="button" className="btn ghost small" onClick={() => onEdit(entry)}>
            <EditIcon />
            编辑
          </button>
          <button type="button" className="btn ghost small danger-text" onClick={() => onDelete(entry)}>
            <TrashIcon />
            删除
          </button>
        </div>
      </header>

      <div className="detail-meta">
        <MetaRow label="账号" value={entry.account} onCopy={() => copyText(entry.account, '账号')} />
        <MetaRow label="绑定邮箱" value={entry.bind_email || '—'} />
        <MetaRow label="绑定手机号" value={formatPhone(entry.bind_phone)} />
        <MetaRow label="创建时间" value={createdAt} />
      </div>

      <div className="secret-card">
        <div className="secret-head">
          <div>
            <h3>密码</h3>
            <p>私密字段，使用条目专属隐私密钥加密存储</p>
          </div>
          <div className="secret-actions">
            {password !== null ? (
              <>
                <span
                  className={`auto-hide ${secondsLeft('password') <= 5 ? 'warning' : ''}`}
                  title="明文将在倒计时结束后自动隐藏"
                >
                  {secondsLeft('password')}s 后自动隐藏
                </span>
                <button type="button" className="btn ghost small" onClick={() => copyText(password, '密码')}>
                  <CopyIcon />
                  复制
                </button>
                <button type="button" className="btn ghost small" onClick={() => void hideField('password')}>
                  <EyeOffIcon />
                  隐藏
                </button>
              </>
            ) : (
              <button
                type="button"
                className="btn ghost small"
                onClick={() => void revealField('password')}
                disabled={loading === 'password'}
              >
                <EyeIcon />
                {loading === 'password' ? '解密中…' : '查看'}
              </button>
            )}
          </div>
        </div>
        <div className={`secret-value ${password === null ? 'masked' : ''}`}>
          {password === null ? '******' : password}
        </div>
      </div>

      <div className="secret-card">
        <div className="secret-head">
          <div>
            <h3>备注</h3>
            <p>私密字段，可记录邮箱、手机号等敏感信息</p>
          </div>
          <div className="secret-actions">
            {!entry.has_note ? null : note !== null ? (
              <>
                <span
                  className={`auto-hide ${secondsLeft('note') <= 5 ? 'warning' : ''}`}
                  title="明文将在倒计时结束后自动隐藏"
                >
                  {secondsLeft('note')}s 后自动隐藏
                </span>
                <button type="button" className="btn ghost small" onClick={() => copyText(note, '备注')}>
                  <CopyIcon />
                  复制
                </button>
                <button type="button" className="btn ghost small" onClick={() => void hideField('note')}>
                  <EyeOffIcon />
                  隐藏
                </button>
              </>
            ) : (
              <button
                type="button"
                className="btn ghost small"
                onClick={() => void revealField('note')}
                disabled={loading === 'note'}
              >
                <EyeIcon />
                {loading === 'note' ? '解密中…' : '查看'}
              </button>
            )}
          </div>
        </div>
        {!entry.has_note ? (
          <div className="secret-value empty">未填写备注</div>
        ) : (
          <div className={`secret-value note ${note === null ? 'masked' : ''}`}>
            {note === null ? '********' : note}
          </div>
        )}
      </div>

      <p className="detail-tip">
        明文查看后 {autoHide} 秒自动隐藏，后端缓存最长保留 {cacheExpire} 秒；离开或隐藏后立即清除。
      </p>
    </section>
  )
}

interface MetaRowProps {
  label: string
  value: string
  onCopy?: () => void
}

/** 详情中的只读信息行。 */
function MetaRow({ label, value, onCopy }: MetaRowProps) {
  return (
    <div className="meta-row">
      <span className="meta-label">{label}</span>
      <span className="meta-value">{value}</span>
      {onCopy ? (
        <button type="button" className="icon-button tiny" onClick={onCopy} aria-label={`复制${label}`}>
          <CopyIcon size={14} />
        </button>
      ) : null}
    </div>
  )
}

/** 展示手机号时去掉国际区号前缀（+86 / 0086）。 */
function formatPhone(value: string): string {
  if (!value) {
    return '—'
  }
  const stripped = value.replace(/^\s*(?:\+\s*86|0086)[\s-]*/, '')
  return stripped || value
}

/** 将 RFC3339 时间格式化为本地时间。 */
function formatTime(value: string): string {
  if (!value) {
    return '—'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return value
  }
  return date.toLocaleString('zh-CN', { hour12: false })
}
