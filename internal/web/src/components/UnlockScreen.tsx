import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { api, ApiError } from '../api'
import { useStrength, validateMasterPassword, isPasswordAcceptable, MIN_MASTER_LENGTH } from '../lib/password'
import { EyeIcon, EyeOffIcon, LockIcon, ShieldIcon } from './Icons'

type Props = {
  mode: 'setup' | 'unlock'
  onUnlocked: () => void
}

export function UnlockScreen({ mode, onUnlocked }: Props) {
  const isSetup = mode === 'setup'
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [reveal, setReveal] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    inputRef.current?.focus()
  }, [mode])

  const strength = useStrength(password, isSetup)
  const canSubmit =
    !busy &&
    (isSetup ? isPasswordAcceptable(password) && confirm.length > 0 : password.length > 0)

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (busy) return
    if (isSetup) {
      const validationError = await validateMasterPassword(password)
      if (validationError) {
        setError(validationError)
        return
      }
      if (password !== confirm) {
        setError('两次输入的主密码不一致')
        return
      }
    } else if (!password) {
      setError('请输入主密码')
      return
    }

    setBusy(true)
    setError('')
    try {
      if (isSetup) {
        await api.createVault(password)
      } else {
        await api.unlock(password)
      }
      onUnlocked()
    } catch (err) {
      setError(err instanceof ApiError || err instanceof Error ? err.message : '操作失败')
      setBusy(false)
      inputRef.current?.focus()
    }
  }

  return (
    <div className="gate">
      <section className="gate-brand">
        <div className="dial" aria-hidden="true" />
        <div className="brand-line">
          <span className="brand-mark">SPM</span>
          <span className="brand-sub">SECURE PASSWORD MANAGER</span>
        </div>

        <div className="brand-copy">
          <h1>
            口令
            <br />
            止于<span className="accent">此。</span>
          </h1>
          <p className="lede">
            所有条目在本机以 Argon2id 派生密钥、AES-256-GCM 整体加密。没有云端，没有同步，没有后门。
          </p>
        </div>

        <ul className="spec">
          <li>
            <span>KDF</span>
            <b>Argon2id · 64 MiB · 3 轮</b>
          </li>
          <li>
            <span>CIPHER</span>
            <b>AES-256-GCM</b>
          </li>
          <li>
            <span>STORAGE</span>
            <b>SPMVAULT 容器 · 原子写入</b>
          </li>
          <li>
            <span>NETWORK</span>
            <b>仅监听 127.0.0.1</b>
          </li>
        </ul>

        <div className="brand-foot">v1.0.0 · by Robin.Young — 本地优先 / 零知识</div>
      </section>

      <section className="gate-form">
        <form className="auth-card" onSubmit={submit}>
          <span className="auth-badge">
            <ShieldIcon size={14} />
            {isSetup ? '首次启动' : '已锁定'}
          </span>
          <h2>{isSetup ? '创建主密码' : '解锁保险库'}</h2>
          <p className="auth-hint">
            {isSetup
              ? '主密码用于派生加密密钥，只存在于你的记忆中。'
              : '输入主密码以解密本地保险库。'}
          </p>

          <label className="field">
            <span className="field-label">主密码</span>
            <div className="input-group">
              <input
                ref={inputRef}
                type={reveal ? 'text' : 'password'}
                value={password}
                onChange={(e) => {
                  setPassword(e.target.value)
                  setError('')
                }}
                autoComplete={isSetup ? 'new-password' : 'current-password'}
                placeholder={isSetup ? `至少 ${MIN_MASTER_LENGTH} 个字符` : '输入主密码'}
                maxLength={1024}
                spellCheck={false}
              />
              <button
                type="button"
                className="icon-btn"
                onClick={() => setReveal((v) => !v)}
                aria-label={reveal ? '隐藏密码' : '显示密码'}
              >
                {reveal ? <EyeOffIcon size={16} /> : <EyeIcon size={16} />}
              </button>
            </div>
          </label>

          {isSetup && (
            <>
              <div className="strength" data-score={strength.score}>
                <div className="strength-bars" aria-hidden="true">
                  {[1, 2, 3, 4].map((level) => (
                    <i key={level} className={level <= strength.score ? 'on' : ''} />
                  ))}
                </div>
                <span>
                  {strength.bits > 0 ? `${strength.label} · 约 ${strength.bits} bit 熵` : ''}
                </span>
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
                <span className="field-label">确认主密码</span>
                <input
                  type={reveal ? 'text' : 'password'}
                  value={confirm}
                  onChange={(e) => {
                    setConfirm(e.target.value)
                    setError('')
                  }}
                  autoComplete="new-password"
                  placeholder="再输入一次"
                  maxLength={1024}
                  spellCheck={false}
                />
              </label>
            </>
          )}

          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}

          <button type="submit" className="btn primary wide" disabled={!canSubmit}>
            {busy
              ? isSetup
                ? '正在加密初始化…'
                : '正在解密…'
              : isSetup
                ? '创建保险库'
                : '解锁'}
          </button>

          <p className="auth-note">
            <LockIcon size={13} />
            {isSetup
              ? '请妥善保管主密码：它不会被保存，遗忘后无法恢复数据。'
              : '连续输错会触发指数退避延迟，空闲 10 分钟自动锁定。'}
          </p>
        </form>
      </section>
    </div>
  )
}
