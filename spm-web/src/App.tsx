import { useCallback, useEffect, useState } from 'react'
import { client } from './api/client'
import { LockScreen } from './components/LockScreen'
import { VaultScreen } from './components/VaultScreen'
import type { Snapshot } from './types'

type Phase = 'connecting' | 'setup' | 'unlock' | 'unlocked' | 'error'

interface BootState {
  phase: Phase
  snapshot: Snapshot | null
  error: string
}

/** 连接本地服务并解析首屏应进入的状态，纯异步、不接触组件状态。 */
async function loadBootState(): Promise<BootState> {
  try {
    await client.connect()
    const status = await client.status()
    if (!status.initialized) {
      return { phase: 'setup', snapshot: null, error: '' }
    }
    if (status.unlocked) {
      return { phase: 'unlocked', snapshot: await client.snapshot(), error: '' }
    }
    return { phase: 'unlock', snapshot: null, error: '' }
  } catch (err) {
    return {
      phase: 'error',
      snapshot: null,
      error: err instanceof Error ? err.message : '无法连接本地服务',
    }
  }
}

/** 应用根组件：负责连接、初始化状态与解锁流程。 */
export default function App() {
  const [phase, setPhase] = useState<Phase>('connecting')
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [error, setError] = useState('')

  const applyBootState = useCallback((next: BootState) => {
    setSnapshot(next.snapshot)
    setError(next.error)
    setPhase(next.phase)
  }, [])

  useEffect(() => {
    void loadBootState().then(applyBootState)
  }, [applyBootState])

  /** 重试连接：先在事件中恢复初始状态，再重新握手。 */
  function retry() {
    setPhase('connecting')
    setError('')
    void loadBootState().then(applyBootState)
  }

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
          <button type="button" className="btn primary" onClick={retry}>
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
