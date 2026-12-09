import { useState, type FormEvent } from 'react'
import { ApiError, client } from '../api/client'
import type { Snapshot } from '../types'
import { EyeIcon, EyeOffIcon, GithubIcon, LockIcon, ShieldIcon } from './Icons'

interface LockScreenProps {
  mode: 'setup' | 'unlock'
  onUnlocked: (snapshot: Snapshot) => void
}

/** 初始化 / 解锁界面。 */
export function LockScreen({ mode, onUnlocked }: LockScreenProps) {
  const [passphrase, setPassphrase] = useState('')
  const [confirm, setConfirm] = useState('')
  const [visible, setVisible] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const isSetup = mode === 'setup'

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError('')
    if ([...passphrase].length < 6) {
      setError('仓库密码至少需要 6 个字符')
      return
    }
    if (isSetup && passphrase !== confirm) {
      setError('两次输入的密码不一致')
      return
    }
    setBusy(true)
    try {
      const snapshot = isSetup ? await client.init(passphrase) : await client.unlock(passphrase)
      setPassphrase('')
      setConfirm('')
      onUnlocked(snapshot)
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message)
      } else {
        setError('操作失败，请稍后重试')
      }
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="lock-page">
      <div className="lock-layout">
        <section className="lock-brand">
          <div className="brand-mark">
            <ShieldIcon size={30} />
          </div>
          <h1>spm</h1>
          <p className="brand-sub">secure password manager</p>
          <ul className="brand-points">
            <li>Argon2id 派生密钥，AES-256-GCM 全量加密</li>
            <li>密码与备注使用独立隐私密钥保护</li>
            <li>通信链路信封加密，口令不明文传输</li>
            <li>本地存储，数据不离开你的设备</li>
          </ul>
          <div className="brand-foot">
            <span>v2.0.0</span>
            <span>Robin.Young</span>
            <a
              className="brand-github"
              href="https://github.com/ryspecx/spm"
              target="_blank"
              rel="noreferrer"
              aria-label="GitHub 仓库：ryspecx/spm"
              title="github.com/ryspecx/spm"
            >
              <GithubIcon size={18} />
            </a>
          </div>
        </section>

        <section className="lock-card">
          <div className="lock-icon">
            <LockIcon size={26} />
          </div>
          <h2>{isSetup ? '创建密码仓库' : '解锁密码仓库'}</h2>
          <p className="lock-hint">
            {isSetup
              ? '设置一个至少 6 位的仓库密码，用于加密全部数据。密码不会被保存，也无法找回，请务必牢记。'
              : '输入仓库密码以解密你的密码数据。'}
          </p>
          <form onSubmit={submit} autoComplete="off">
            <label className="field">
              <span>仓库密码</span>
              <div className="input-wrap">
                <input
                  type={visible ? 'text' : 'password'}
                  value={passphrase}
                  onChange={(event) => setPassphrase(event.target.value)}
                  placeholder="至少 6 个字符"
                  autoFocus
                  spellCheck={false}
                />
                <button
                  type="button"
                  className="input-tail"
                  onClick={() => setVisible((value) => !value)}
                  aria-label={visible ? '隐藏密码' : '显示密码'}
                >
                  {visible ? <EyeOffIcon size={17} /> : <EyeIcon size={17} />}
                </button>
              </div>
            </label>
            {isSetup ? (
              <label className="field">
                <span>确认密码</span>
                <input
                  type={visible ? 'text' : 'password'}
                  value={confirm}
                  onChange={(event) => setConfirm(event.target.value)}
                  placeholder="再次输入仓库密码"
                  spellCheck={false}
                />
              </label>
            ) : null}
            {error ? <p className="form-error">{error}</p> : null}
            <button type="submit" className="btn primary block" disabled={busy}>
              {busy ? '处理中…' : isSetup ? '创建并解锁' : '解锁'}
            </button>
          </form>
          <p className="lock-note">
            {isSetup ? '提示：密码可包含空格，前后空格同样有效。' : '连续解锁失败会自动锁定并清除内存中的密钥。'}
          </p>
        </section>
      </div>
    </div>
  )
}
