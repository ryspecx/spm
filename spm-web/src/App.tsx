import { useCallback, useEffect, useState } from 'react'
import { client } from './api/client'
import { LockScreen } from './components/LockScreen'
import { VaultScreen } from './components/VaultScreen'
import type { Snapshot } from './types'

type Phase = 'connecting' | 'setup' | 'unlock' | 'unlocked' | 'error'

/** 应用根组件：负责连接、初始化状态与解锁流程。 */
export default function App() {
  const [phase, setPhase] = useState<Phase>('connecting')
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [error, setError] = useState('')

  const bootstrap = useCallback(async () => {
    setPhase('connecting')
    setError('')
    try {
      await client.connect()
      const status = await client.status()
      if (!status.initialized) {
        setPhase('setup')
        return
      }
      if (status.unlocked) {
        const current = await client.snapshot()
        setSnapshot(current)
        setPhase('unlocked')
        return
      }
      setPhase('unlock')
    } catch (err) {
      setError(err instanceof Error ? err.message : '无法连接本地服务')
      setPhase('error')
    }
  }, [])

  useEffect(() => {
    void bootstrap()
  }, [bootstrap])

  function handleUnlocked(initial: Snapshot) {
    setSnapshot(initial)
    setPhase('unlocked')
  }

  function handleLocked() {
    setSnapshot(null)
    setPhase('unlock')
  }

  if (phase === 'unlocked' && snapshot) {
    return <VaultScreen initialSnapshot={snapshot} onLocked={handleLocked} />
  }

  if (phase === 'setup' || phase === 'unlock') {
    return <LockScreen mode={phase} onUnlocked={handleUnlocked} />
  }

  return (
    <div className="boot-page">
      {phase === 'error' ? (
        <div className="boot-card">
          <h1>无法连接本地服务</h1>
          <p>{error}</p>
          <button type="button" className="btn primary" onClick={() => void bootstrap()}>
            重试连接
          </button>
        </div>
      ) : (
        <div className="boot-card connecting">
          <span className="spinner" aria-hidden="true" />
          <h1>正在建立安全通道</h1>
          <p>RSA4096 握手 · AES-256-GCM 加密通信</p>
        </div>
      )}
    </div>
  )
}
