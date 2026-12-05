import { useEffect, useRef, useState } from 'react'

/**
 * 前端空闲计时：无操作达到 idleSeconds 后触发锁定，
 * 并在用户活跃时发送轻量心跳，让服务端会话与本地状态保持一致。
 */
export function useIdleLock(idleSeconds: number, onIdle: () => void): number {
  const [remaining, setRemaining] = useState(idleSeconds)
  const lastActive = useRef(Date.now())
  const callback = useRef(onIdle)
  callback.current = onIdle

  useEffect(() => {
    const mark = () => {
      lastActive.current = Date.now()
    }
    const events: (keyof WindowEventMap)[] = [
      'pointerdown',
      'pointermove',
      'keydown',
      'wheel',
      'touchstart',
    ]
    for (const event of events) {
      window.addEventListener(event, mark, { passive: true })
    }

    const ticker = window.setInterval(() => {
      const left = idleSeconds - Math.floor((Date.now() - lastActive.current) / 1000)
      setRemaining(Math.max(0, left))
      if (left <= 0) {
        callback.current()
      }
    }, 1000)

    const heartbeat = window.setInterval(() => {
      if (Date.now() - lastActive.current < 60_000) {
        void fetch('/api/status', { credentials: 'same-origin' }).catch(() => undefined)
      }
    }, 45_000)

    return () => {
      for (const event of events) {
        window.removeEventListener(event, mark)
      }
      window.clearInterval(ticker)
      window.clearInterval(heartbeat)
    }
  }, [idleSeconds])

  return remaining
}
