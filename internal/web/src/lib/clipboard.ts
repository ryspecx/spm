import { loadClipboardClearDelay } from './preferences'

// 复制口令等敏感内容后，隔多久自动清空剪贴板（时长可在设置里配置，0 表示不清空）。

let clearTimer: ReturnType<typeof setTimeout> | null = null
let lastSensitive: string | null = null

/** 写入剪贴板：优先 Clipboard API，失败回退到临时 textarea + execCommand。 */
export async function copyToClipboard(value: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value)
      return
    } catch {
      // 回退到兼容方案
    }
  }
  const ta = document.createElement('textarea')
  ta.value = value
  ta.setAttribute('readonly', '')
  ta.style.position = 'fixed'
  ta.style.top = '-1000px'
  ta.style.opacity = '0'
  document.body.appendChild(ta)
  ta.select()
  ta.setSelectionRange(0, ta.value.length)
  try {
    if (!document.execCommand('copy')) throw new Error('copy failed')
  } finally {
    document.body.removeChild(ta)
  }
}

/** 清空剪贴板（尽力而为，失败不抛错）。 */
export async function clearClipboard(): Promise<void> {
  try {
    await copyToClipboard('')
  } catch {
    /* ignore */
  }
}

async function readClipboard(): Promise<string | null> {
  if (!navigator.clipboard?.readText) return null
  try {
    return await navigator.clipboard.readText()
  } catch {
    return null
  }
}

// 仅当剪贴板里仍是我们写入的敏感内容时才清空，避免误清用户复制的其它内容。
async function clearIfStill(value: string): Promise<void> {
  const current = await readClipboard()
  if (current === null || current === value) {
    await clearClipboard()
  }
}

/** 定时清空最近一次复制的敏感内容；重复调用会重置计时器。用户禁用时不做任何事。 */
export function scheduleSensitiveClear(value: string, onCleared?: () => void): void {
  cancelSensitiveClear()
  const delay = loadClipboardClearDelay()
  if (delay <= 0) {
    return
  }
  lastSensitive = value
  clearTimer = setTimeout(() => {
    clearTimer = null
    const expected = lastSensitive
    lastSensitive = null
    if (expected === null) return
    void clearIfStill(expected).then(() => onCleared?.())
  }, delay)
}

/** 取消待执行的自动清空（例如用户随后复制了非敏感内容）。 */
export function cancelSensitiveClear(): void {
  if (clearTimer !== null) {
    clearTimeout(clearTimer)
    clearTimer = null
  }
  lastSensitive = null
}

/** 锁定/离开页面时立即触发：若敏感内容仍在剪贴板则清空，并取消计时器；用户禁用自动清空时跳过。 */
export function flushSensitiveClear(): void {
  if (clearTimer !== null) {
    clearTimeout(clearTimer)
    clearTimer = null
  }
  const expected = lastSensitive
  lastSensitive = null
  if (expected === null) return
  if (loadClipboardClearDelay() <= 0) return
  void clearIfStill(expected)
}
