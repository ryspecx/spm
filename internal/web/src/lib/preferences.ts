const STORAGE_KEY = 'spm.font-scale'

export type FontScaleOption = { value: number; label: string }

export const FONT_SCALES: FontScaleOption[] = [
  { value: 0.9, label: '小' },
  { value: 1, label: '标准' },
  { value: 1.1, label: '大' },
  { value: 1.2, label: '特大' },
]

/** 读取保存的字号系数，非法值或存储不可用时回落到 100%。 */
export function loadFontScale(): number {
  try {
    const saved = Number(localStorage.getItem(STORAGE_KEY))
    if (FONT_SCALES.some((item) => item.value === saved)) return saved
  } catch {
    // 隐私模式等场景下 localStorage 不可用，使用默认字号
  }
  return 1
}

/** 把字号系数写入根节点，所有 calc(... * var(--fs-scale)) 立即生效。 */
export function applyFontScale(value: number) {
  document.documentElement.style.setProperty('--fs-scale', String(value))
}

export function saveFontScale(value: number) {
  try {
    localStorage.setItem(STORAGE_KEY, String(value))
  } catch {
    // 存储失败时仅本次会话生效
  }
}

const CLIPBOARD_CLEAR_KEY = 'spm.clipboard-clear-ms'

export type ClipboardClearOption = { value: number; label: string }

// 复制口令后的自动清空时长；value 为 0 表示不自动清空。
export const CLIPBOARD_CLEAR_OPTIONS: ClipboardClearOption[] = [
  { value: 15_000, label: '15 秒' },
  { value: 25_000, label: '25 秒' },
  { value: 60_000, label: '60 秒' },
  { value: 0, label: '从不' },
]

export const DEFAULT_CLIPBOARD_CLEAR_MS = 25_000

export function loadClipboardClearDelay(): number {
  try {
    const saved = Number(localStorage.getItem(CLIPBOARD_CLEAR_KEY))
    if (CLIPBOARD_CLEAR_OPTIONS.some((item) => item.value === saved)) return saved
  } catch {
    // localStorage 不可用时使用默认值
  }
  return DEFAULT_CLIPBOARD_CLEAR_MS
}

export function saveClipboardClearDelay(ms: number) {
  try {
    localStorage.setItem(CLIPBOARD_CLEAR_KEY, String(ms))
  } catch {
    // 存储失败时仅本次会话生效
  }
}
