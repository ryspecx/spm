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
