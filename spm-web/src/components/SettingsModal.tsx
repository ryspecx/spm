import { useState, type FormEvent } from 'react'
import { client } from '../api/client'
import type { Settings, Snapshot } from '../types'
import { Modal } from './Modal'

interface SettingsModalProps {
  snapshot: Snapshot
  zoom: number
  onClose: () => void
  onSaved: (snapshot: Snapshot) => void
  onError: (message: string) => void
  onZoom: (zoom: number) => void
  onPreviewFont: (font: Settings['font_size']) => void
}

const FONT_OPTIONS: Array<{ value: Settings['font_size']; label: string }> = [
  { value: 'small', label: '小' },
  { value: 'normal', label: '标准' },
  { value: 'medium', label: '较大' },
  { value: 'large', label: '大' },
]

/** 仓库参数设置弹窗。 */
export function SettingsModal({
  snapshot,
  zoom,
  onClose,
  onSaved,
  onError,
  onZoom,
  onPreviewFont,
}: SettingsModalProps) {
  const [form, setForm] = useState<Settings>(snapshot.settings)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  function update<K extends keyof Settings>(key: K, value: Settings[K]) {
    setForm((prev) => ({ ...prev, [key]: value }))
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError('')
    if (form.idle_timeout_seconds < 5 || form.idle_timeout_seconds > 300) {
      setError('仓库自锁定时间需在 5~300 秒之间')
      return
    }
    if (form.clip_timeout_seconds < 0 || form.clip_timeout_seconds > 60) {
      setError('剪贴板清理时间需在 0~60 秒之间')
      return
    }
    if (form.cache_expire_seconds < 1 || form.cache_expire_seconds > 3600) {
      setError('缓存过期时间需在 1~3600 秒之间')
      return
    }
    if (form.auto_hide_seconds < 1 || form.auto_hide_seconds > 3600) {
      setError('自动隐藏时间需在 1~3600 秒之间')
      return
    }
    setBusy(true)
    try {
      const next = await client.updateSettings(form)
      onSaved(next)
    } catch (err) {
      const message = err instanceof Error ? err.message : '保存设置失败'
      setError(message)
      onError(message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title="参数设置"
      subtitle="所有设置随仓库数据加密保存"
      onClose={onClose}
      width={560}
      footer={
        <>
          <button type="button" className="btn ghost" onClick={onClose} disabled={busy}>
            取消
          </button>
          <button type="submit" form="settings-form" className="btn primary" disabled={busy}>
            {busy ? '保存中…' : '保存设置'}
          </button>
        </>
      }
    >
      <form id="settings-form" className="settings-form" onSubmit={submit}>
        <label className="field">
          <span>仓库自锁定时间（5~300 秒）</span>
          <input
            type="number"
            min={5}
            max={300}
            value={form.idle_timeout_seconds}
            onChange={(event) => update('idle_timeout_seconds', Number(event.target.value))}
          />
          <small className="field-hint">无操作达到该时间后自动锁定并清除密钥。</small>
        </label>
        <label className="field">
          <span>剪贴板清理时间（0~60 秒）</span>
          <input
            type="number"
            min={0}
            max={60}
            value={form.clip_timeout_seconds}
            onChange={(event) => update('clip_timeout_seconds', Number(event.target.value))}
          />
          <small className="field-hint">0 表示不自动清理；仅在剪贴板内容仍为复制的数据时才清除。</small>
        </label>
        <label className="field">
          <span>明文缓存过期时间（1~3600 秒）</span>
          <input
            type="number"
            min={1}
            max={3600}
            value={form.cache_expire_seconds}
            onChange={(event) => update('cache_expire_seconds', Number(event.target.value))}
          />
          <small className="field-hint">密码或备注明文在后端缓存的时间，到期自动清除。</small>
        </label>
        <label className="field">
          <span>明文自动隐藏时间（1~3600 秒）</span>
          <input
            type="number"
            min={1}
            max={3600}
            value={form.auto_hide_seconds}
            onChange={(event) => update('auto_hide_seconds', Number(event.target.value))}
          />
          <small className="field-hint">查看密码或备注后倒计时隐藏明文，默认 10 秒。</small>
        </label>
        <div className="field">
          <span>页面字体大小</span>
          <div className="segmented">
            {FONT_OPTIONS.map((option) => (
              <button
                key={option.value}
                type="button"
                className={form.font_size === option.value ? 'active' : ''}
                onClick={() => {
                  update('font_size', option.value)
                  onPreviewFont(option.value)
                }}
              >
                {option.label}
              </button>
            ))}
          </div>
        </div>
        <div className="field">
          <span>字体缩放（{Math.round(zoom * 100)}%）</span>
          <input
            type="range"
            min={0.85}
            max={1.4}
            step={0.05}
            value={zoom}
            onChange={(event) => onZoom(Number(event.target.value))}
          />
          <small className="field-hint">在所选字体尺寸基础上进一步微调，仅影响当前浏览器。</small>
        </div>
        {error ? <p className="form-error">{error}</p> : null}
      </form>
    </Modal>
  )
}
