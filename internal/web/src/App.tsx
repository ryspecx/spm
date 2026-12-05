import { useCallback, useEffect, useState } from 'react'
import { api } from './api'
import type { Status } from './types'
import { loadZxcvbn } from './lib/password'
import { UnlockScreen } from './components/UnlockScreen'
import { VaultScreen } from './components/VaultScreen'

type Phase = 'boot' | 'setup' | 'locked' | 'ready' | 'offline'

export default function App() {
  const [phase, setPhase] = useState<Phase>('boot')
  const [status, setStatus] = useState<Status | null>(null)
  const [bootError, setBootError] = useState('')

  const refresh = useCallback(async () => {
    try {
      const next = await api.status()
      setStatus(next)
      setPhase(!next.initialized ? 'setup' : next.unlocked ? 'ready' : 'locked')
    } catch (err) {
      setBootError(err instanceof Error ? err.message : '无法连接本地服务')
      setPhase('offline')
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  // 解锁后在后台非阻塞地预取 zxcvbn 字典，让“修改主密码”打开时无需等待。
  useEffect(() => {
    if (phase === 'ready') void loadZxcvbn()
  }, [phase])

  const handleLocked = useCallback(() => {
    setPhase('boot')
    void refresh()
  }, [refresh])

  if (phase === 'boot') {
    return (
      <div className="boot">
        <span className="boot-mark">SPM</span>
        <p>正在连接本地保险库…</p>
      </div>
    )
  }

  if (phase === 'offline') {
    return (
      <div className="boot">
        <span className="boot-mark">SPM</span>
        <p className="err">{bootError}</p>
        <button
          type="button"
          className="btn ghost"
          onClick={() => {
            setBootError('')
            setPhase('boot')
            void refresh()
          }}
        >
          重试
        </button>
      </div>
    )
  }

  if (phase === 'ready' && status) {
    return <VaultScreen status={status} onLocked={handleLocked} />
  }

  return <UnlockScreen mode={phase === 'setup' ? 'setup' : 'unlock'} onUnlocked={() => void refresh()} />
}
