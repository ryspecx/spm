import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { api } from '../api'
import { FONT_SCALES } from '../lib/preferences'
import { useStrength, validateMasterPassword, MIN_MASTER_LENGTH } from '../lib/password'
import { ArrowLeftIcon, CloseIcon, LockIcon, SettingsIcon, ShieldIcon } from './Icons'

// 数字输入规范化：只保留数字并夹取到 [min, max]，去除前导零；空串表示未填写。
function sanitizeInt(value: string, min: number, max: number): string {
  const digits = value.replace(/[^\d]/g, '')
  if (digits === '') return ''
  const n = Number(digits)
  if (n > max) return String(max)
  if (n < min) return String(min)
  return String(n)
}

type Props = {
  scale: number
  onChange: (value: number) => void
  clipboardClearMs: number
  onClipboardClearChange: (ms: number) => void
  onChangePassword: (current: string, next: string) => Promise<void>
  onClose: () => void
}

type View = 'menu' | 'appearance' | 'security' | 'password'

export function SettingsDialog({
  scale,
  onChange,
  clipboardClearMs,
  onClipboardClearChange,
  onChangePassword,
  onClose,
}: Props) {
  const [view, setView] = useState<View>('menu')
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [port, setPort] = useState<number | null>(null)
  const [portInput, setPortInput] = useState('')
  const [savingPort, setSavingPort] = useState(false)
  const [portSaved, setPortSaved] = useState(false)
  const [clipboardInput, setClipboardInput] = useState(() => String(Math.round(clipboardClearMs / 1000)))
  const [savingClipboard, setSavingClipboard] = useState(false)
  const [clipboardSaved, setClipboardSaved] = useState(false)
  const currentClipboardSeconds = Math.round(clipboardClearMs / 1000)
  const portError = port !== null && portInput.trim() === '' ? '请输入端口（1-65535 的整数）' : ''
  const clipboardError = clipboardInput.trim() === '' ? '请输入秒数（0-86400，0 表示不自动清空）' : ''
  const closeRef = useRef(onClose)
  closeRef.current = onClose
  const busyRef = useRef(busy)
  busyRef.current = busy
  const strength = useStrength(next, view === 'password')

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !busyRef.current) closeRef.current()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  // 进入安全设置时拉取当前端口。
  useEffect(() => {
    if (view !== 'security' || port !== null) return
    api
      .fetchSettings()
      .then((s) => {
        setPort(s.port)
        setPortInput(String(s.port))
      })
      .catch((err) => setError(err instanceof Error ? err.message : '读取设置失败'))
  }, [view, port])

  // 剪贴板延时输入框始终与父组件的最新值同步（config.json 可能被外部修改）。
  useEffect(() => {
    setClipboardInput(String(currentClipboardSeconds))
    setClipboardSaved(false)
  }, [currentClipboardSeconds])

  async function saveClipboard() {
    const n = Number(clipboardInput)
    if (!Number.isInteger(n) || n < 0 || n > 86400) {
      setError('剪贴板清空延迟必须是 0-86400 之间的整数（0 表示不自动清空）')
      return
    }
    setSavingClipboard(true)
    setError('')
    try {
      await api.updateClipboardClear(n)
      setClipboardSaved(true)
      onClipboardClearChange(n * 1000) // 成功后通知父组件更新内存计时器与显示
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setSavingClipboard(false)
    }
  }

  async function savePort() {
    const n = Number(portInput)
    if (!Number.isInteger(n) || n < 1 || n > 65535) {
      setError('端口必须是 1-65535 的整数')
      return
    }
    setSavingPort(true)
    setError('')
    try {
      const res = await api.updatePort(n)
      setPort(n)
      setPortSaved(res.restartRequired)
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setSavingPort(false)
    }
  }

  async function submitPassword(event: FormEvent) {
    event.preventDefault()
    if (busy) return
    if (!current) {
      setError('请输入当前主密码')
      return
    }
    const validationError = await validateMasterPassword(next)
    if (validationError) {
      setError(validationError)
      return
    }
    if (next !== confirm) {
      setError('两次输入的新主密码不一致')
      return
    }

    setBusy(true)
    setError('')
    try {
      await onChangePassword(current, next)
      setCurrent('')
      setNext('')
      setConfirm('')
    } catch (err) {
      setError(err instanceof Error ? err.message : '修改失败')
    } finally {
      setBusy(false)
    }
  }

  const title =
    view === 'menu' ? '设置' : view === 'appearance' ? '页面设置' : view === 'security' ? '安全设置' : '修改主密码'

  return (
    <div
      className="modal-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget && !busy) onClose()
      }}
    >
      <div className="modal settings" role="dialog" aria-modal="true" aria-labelledby="settings-title">
        <header className="modal-head">
          <div className="settings-title">
            {view !== 'menu' && (
              <button
                type="button"
                className="icon-btn ghost settings-back"
                onClick={() => setView('menu')}
                aria-label="返回设置"
                disabled={busy}
              >
                <ArrowLeftIcon size={16} />
              </button>
            )}
            <div>
              <span className="eyebrow">{view === 'menu' ? '偏好与安全' : '设置'}</span>
              <h2 id="settings-title">{title}</h2>
            </div>
          </div>
          <button type="button" className="icon-btn ghost" onClick={onClose} aria-label="关闭" disabled={busy}>
            <CloseIcon size={18} />
          </button>
        </header>

        <div className="settings-body">
          {view === 'menu' && (
            <nav className="settings-menu" aria-label="设置分类">
              <button type="button" className="settings-menu-row" onClick={() => setView('appearance')}>
                <span className="menu-icon">
                  <SettingsIcon size={17} />
                </span>
                <span className="menu-text">
                  <b>页面设置</b>
                  <em>字体大小 · 当前 {Math.round(scale * 100)}%</em>
                </span>
                <span className="menu-arrow" aria-hidden="true">
                  <ArrowLeftIcon size={16} />
                </span>
              </button>

              <button type="button" className="settings-menu-row" onClick={() => { setError(''); setView('security') }}>
                <span className="menu-icon">
                  <ShieldIcon size={17} />
                </span>
                <span className="menu-text">
                  <b>安全</b>
                  <em>
                    剪贴板自动清空 · 当前{' '}
                    {clipboardClearMs <= 0 ? '从不' : `${currentClipboardSeconds} 秒`}
                  </em>
                </span>
                <span className="menu-arrow" aria-hidden="true">
                  <ArrowLeftIcon size={16} />
                </span>
              </button>

              <button type="button" className="settings-menu-row" onClick={() => setView('password')}>
                <span className="menu-icon">
                  <LockIcon size={17} />
                </span>
                <span className="menu-text">
                  <b>修改主密码</b>
                  <em>重新包装数据密钥，条目密文保持不变</em>
                </span>
                <span className="menu-arrow" aria-hidden="true">
                  <ArrowLeftIcon size={16} />
                </span>
              </button>
            </nav>
          )}

          {view === 'appearance' && (
            <section className="settings-section" aria-labelledby="appearance-title">
              <div className="settings-section-head">
                <h3 id="appearance-title">字体大小</h3>
                <p>字号偏好仅保存在本机浏览器。</p>
              </div>
              <div className="settings-row">
                <div className="settings-label">
                  <span>界面字号</span>
                  <em>当前 {Math.round(scale * 100)}%</em>
                </div>
                <div className="seg" role="group" aria-label="字体大小">
                  {FONT_SCALES.map((option) => (
                    <button
                      key={option.label}
                      type="button"
                      className={scale === option.value ? 'fs-chip active' : 'fs-chip'}
                      aria-pressed={scale === option.value}
                      onClick={() => onChange(option.value)}
                    >
                      {option.label}
                    </button>
                  ))}
                </div>
              </div>
              <p className="settings-preview">Secure Password Manager · 保险库条目 · 0123</p>
            </section>
          )}

          {view === 'security' && (
            <>
              {error && <p className="settings-hint error" role="alert">{error}</p>}
              <section className="settings-section" aria-labelledby="clipboard-title">
                <div className="settings-section-head">
                  <h3 id="clipboard-title">剪贴板自动清空</h3>
                  <p>复制口令后，超过设定时长自动清空剪贴板；取值 0-86400 秒，设为 0 则不会自动清空（包括锁定保险库时）。保存后即时生效。</p>
                </div>
                <div className="settings-row">
                  <div className="settings-label">
                    <span>清空延迟</span>
                    <em>当前 {clipboardClearMs <= 0 ? '从不' : `${currentClipboardSeconds} 秒`}</em>
                  </div>
                  <div className="port-editor">
                    <input
                      type="text"
                      inputMode="numeric"
                      value={clipboardInput}
                      onChange={(event) => {
                        setClipboardInput(sanitizeInt(event.target.value, 0, 86400))
                        setClipboardSaved(false)
                        setError('')
                      }}
                      disabled={savingClipboard}
                      aria-invalid={clipboardError !== ''}
                    />
                    <span className="settings-suffix">秒</span>
                    <button
                      type="button"
                      onClick={saveClipboard}
                      disabled={savingClipboard || clipboardError !== '' || clipboardInput === String(currentClipboardSeconds)}
                    >
                      {savingClipboard ? '保存中…' : '保存'}
                    </button>
                  </div>
                </div>
                {clipboardError && <p className="settings-hint error" role="alert">{clipboardError}</p>}
                {clipboardSaved && <p className="settings-hint">已保存，即时生效。</p>}
              </section>

              <section className="settings-section" aria-labelledby="bind-title">
                <div className="settings-section-head">
                  <h3 id="bind-title">监听地址</h3>
                  <p>仅监听本机回环地址 127.0.0.1，可在此修改服务端口（1-65535 的整数）；保存后需重启应用生效。</p>
                </div>
                <div className="settings-row">
                  <div className="settings-label">
                    <span>服务端口</span>
                    <em>当前 127.0.0.1:{port === null ? '—' : port}</em>
                  </div>
                  <div className="port-editor">
                    <span className="port-host">127.0.0.1 :</span>
                    <input
                      type="text"
                      inputMode="numeric"
                      value={portInput}
                      onChange={(event) => {
                        setPortInput(sanitizeInt(event.target.value, 1, 65535))
                        setPortSaved(false)
                        setError('')
                      }}
                      disabled={port === null || savingPort}
                      aria-invalid={portError !== ''}
                    />
                    <button
                      type="button"
                      onClick={savePort}
                      disabled={port === null || savingPort || portError !== '' || portInput === String(port)}
                    >
                      {savingPort ? '保存中…' : '保存'}
                    </button>
                  </div>
                </div>
                {portError && <p className="settings-hint error" role="alert">{portError}</p>}
                {portSaved && <p className="settings-hint">已保存，请重启应用使新端口生效。</p>}
              </section>
            </>
          )}

          {view === 'password' && (
            <section className="settings-section" aria-labelledby="security-title">
              <div className="settings-section-head">
                <h3 id="security-title">更新主密码</h3>
                <p>修改主密码只重新包装数据密钥，条目密文保持不变。</p>
              </div>

              <form className="password-settings" onSubmit={submitPassword}>
                <label className="field">
                  <span className="field-label">当前主密码</span>
                  <input
                    type="password"
                    value={current}
                    onChange={(event) => {
                      setCurrent(event.target.value)
                      setError('')
                    }}
                    autoComplete="current-password"
                    disabled={busy}
                  />
                </label>

                <label className="field">
                  <span className="field-label">新主密码</span>
                  <input
                    type="password"
                    value={next}
                    onChange={(event) => {
                      setNext(event.target.value)
                      setError('')
                    }}
                    autoComplete="new-password"
                    placeholder={`至少 ${MIN_MASTER_LENGTH} 个字符`}
                    disabled={busy}
                  />
                </label>

                <div className="strength" data-score={strength.score}>
                  <div className="strength-bars" aria-hidden="true">
                    {[1, 2, 3, 4].map((level) => (
                      <i key={level} className={level <= strength.score ? 'on' : ''} />
                    ))}
                  </div>
                  <span>{strength.bits > 0 ? `${strength.label} · 约 ${strength.bits} bit 熵` : ''}</span>
                  {strength.warning && <p className="strength-feedback warn">{strength.warning}</p>}
                  {strength.suggestions.length > 0 && (
                    <ul className="strength-feedback">
                      {strength.suggestions.slice(0, 3).map((tip) => (
                        <li key={tip}>{tip}</li>
                      ))}
                    </ul>
                  )}
                </div>

                <label className="field">
                  <span className="field-label">确认新主密码</span>
                  <input
                    type="password"
                    value={confirm}
                    onChange={(event) => {
                      setConfirm(event.target.value)
                      setError('')
                    }}
                    autoComplete="new-password"
                    disabled={busy}
                  />
                </label>

                {error && (
                  <p className="form-error" role="alert">
                    {error}
                  </p>
                )}

                <div className="settings-submit">
                  <span>旧主密码将在更新后立即失效</span>
                  <button type="submit" className="btn primary small" disabled={busy}>
                    <LockIcon size={14} />
                    {busy ? '更新中…' : '更新主密码'}
                  </button>
                </div>
              </form>
            </section>
          )}
        </div>

        <footer className="modal-foot">
          <span className="modal-hint">所有数据仍只保存在本机</span>
          <div className="modal-actions">
            <button type="button" className="btn ghost" onClick={onClose} disabled={busy}>
              完成
            </button>
          </div>
        </footer>
      </div>
    </div>
  )
}
