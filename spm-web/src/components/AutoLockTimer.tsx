import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError, client } from '../api/client'
import { LockIcon } from './Icons'

interface AutoLockTimerProps {
  idleSeconds: number
  onLocked: () => void
}

/**
 * 自动锁定倒计时。心跳与秒级计时都收敛在组件内部，
 * 避免每秒刷新整个主界面拖慢输入与分类切换。
 */
export function AutoLockTimer({ idleSeconds, onLocked }: AutoLockTimerProps) {
  const [remaining, setRemaining] = useState(idleSeconds)
  const remainingRef = useRef(idleSeconds)
  // 截止时间与最近活动时间在 effect 中初始化，避免渲染期调用 Date.now()。
  const deadlineRef = useRef(0)
  const lastActivityRef = useRef(0)
  const lastSyncRef = useRef(0)
  const lockedRef = useRef(onLocked)

  // 回调通过 ref 转发，避免父组件重渲染导致心跳 effect 反复重建。
  useEffect(() => {
    lockedRef.current = onLocked
  }, [onLocked])

  // 只有剩余秒数真正变化时才更新状态，避免无意义的重渲染。
  const update = useCallback((next: number) => {
    if (next === remainingRef.current) {
      return
    }
    remainingRef.current = next
    setRemaining(next)
  }, [])

  // 记录用户操作，用于向前端倒计时与后端心跳上报活动。
  useEffect(() => {
    if (deadlineRef.current === 0) {
      const start = Date.now()
      lastActivityRef.current = start
      deadlineRef.current = start + idleSeconds * 1000
    }
    const onActivity = () => {
      const now = Date.now()
      lastActivityRef.current = now
      deadlineRef.current = now + idleSeconds * 1000
      update(idleSeconds)
    }
    const events: Array<keyof WindowEventMap> = ['mousemove', 'mousedown', 'keydown', 'touchstart', 'wheel']
    events.forEach((name) => window.addEventListener(name, onActivity, { passive: true }))
    return () => {
      events.forEach((name) => window.removeEventListener(name, onActivity))
    }
  }, [idleSeconds, update])

  // 心跳同步后端剩余时间：失去焦点时也能及时感知后端已锁定，并展示倒计时。
  useEffect(() => {
    let stopped = false
    let lockTriggered = false
    const lockNow = () => {
      if (lockTriggered) {
        return
      }
      lockTriggered = true
      stopped = true
      void client.lock().catch(() => undefined)
      lockedRef.current()
    }

    /** 按本地截止时间取整剩余秒数，显示只依赖这一个时钟。 */
    const localLeft = () => Math.max(0, Math.ceil((deadlineRef.current - Date.now()) / 1000))

    let firstSync = true

    const sync = async () => {
      if (stopped) {
        return
      }
      try {
        const active = lastActivityRef.current > lastSyncRef.current
        const state = await client.heartbeat(active)
        lastSyncRef.current = Date.now()
        if (stopped) {
          return
        }
        if (!state.unlocked) {
          stopped = true
          lockedRef.current()
          return
        }
        const left = Math.max(0, state.idle_remaining_seconds)
        if (left <= 0) {
          update(0)
          lockNow()
          return
        }
        // 服务端按秒向下取整，与本地向上取整天然存在 1 秒差异；
        // 仅在首次同步或空闲状态出现明显偏差时校正截止时间，
        // 避免每次心跳都把数字往回拽而出现跳秒。
        if (firstSync || (!active && Math.abs(left - localLeft()) > 2)) {
          deadlineRef.current = Date.now() + left * 1000
        }
        firstSync = false
        update(localLeft())
      } catch (error) {
        if (error instanceof ApiError && error.code === 'locked') {
          stopped = true
          lockedRef.current()
        }
      }
    }

    void sync()
    const pollTimer = window.setInterval(() => {
      void sync()
    }, 2000)
    // 250ms 轮询只为对齐秒边界；数值未变化时不会触发渲染，也不会跳秒。
    const tickTimer = window.setInterval(() => {
      if (stopped) {
        return
      }
      const left = localLeft()
      update(left)
      if (left <= 0) {
        lockNow()
      }
    }, 250)

    return () => {
      stopped = true
      window.clearInterval(pollTimer)
      window.clearInterval(tickTimer)
    }
  }, [update])

  return (
    <span
      className={`lock-countdown ${remaining <= 15 ? 'warning' : ''}`}
      title="无操作后自动锁定仓库的剩余时间"
      role="timer"
      aria-live="off"
    >
      <span className={`countdown-dot ${remaining % 2 === 0 ? 'on' : 'off'}`} aria-hidden="true" />
      <LockIcon size={15} />
      <span className="countdown-label">自动锁定</span>
      <strong className="countdown-time">{formatCountdown(remaining)}</strong>
    </span>
  )
}

/** 把剩余秒数格式化为 m:ss。 */
function formatCountdown(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds))
  const minutes = Math.floor(safe / 60)
  const seconds = safe % 60
  return `${minutes}:${String(seconds).padStart(2, '0')}`
}
