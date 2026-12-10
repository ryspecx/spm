export type ThemeId =
  | 'aurora'
  | 'ocean'
  | 'violet'
  | 'frost'
  | 'sky'
  | 'blossom'

export type ThemeScheme = 'dark' | 'light'

export interface ThemeOption {
  id: ThemeId
  label: string
  description: string
  scheme: ThemeScheme
  /** 预览用主色。 */
  accent: string
  /** 预览用辅助色。 */
  secondary: string
  /** 预览用背景色。 */
  surface: string
}

export const DEFAULT_THEME: ThemeId = 'aurora'

export const THEME_STORAGE_KEY = 'spm.theme'

export const THEMES: ThemeOption[] = [
  {
    id: 'aurora',
    label: '极光玻璃',
    description: '玻璃拟态与柔和光晕，通透温润（默认）',
    scheme: 'dark',
    accent: '#2dd4bf',
    secondary: '#818cf8',
    surface: '#0b1521',
  },
  {
    id: 'ocean',
    label: '深海蓝调',
    description: '扁平化深蓝面板，细亮边与色条，利落冷静',
    scheme: 'dark',
    accent: '#38bdf8',
    secondary: '#60a5fa',
    surface: '#071523',
  },
  {
    id: 'violet',
    label: '暮光紫',
    description: '霓虹紫粉与药丸圆角，光晕最强、氛围感十足',
    scheme: 'dark',
    accent: '#c084fc',
    secondary: '#f472b6',
    surface: '#120b1f',
  },
  {
    id: 'frost',
    label: '霜白极光',
    description: '通透霜白玻璃配青绿点缀，明亮而不刺眼',
    scheme: 'light',
    accent: '#0d9488',
    secondary: '#6366f1',
    surface: '#eef3f8',
  },
  {
    id: 'sky',
    label: '晴空浅蓝',
    description: '白底浅蓝、扁平面板与细色条，清爽利落',
    scheme: 'light',
    accent: '#0284c7',
    secondary: '#2563eb',
    surface: '#eaf3fb',
  },
  {
    id: 'blossom',
    label: '樱雾粉',
    description: '粉紫渐变、药丸控件与柔光，温柔有氛围',
    scheme: 'light',
    accent: '#a855f7',
    secondary: '#ec4899',
    surface: '#fbf1f7',
  },
]

function isThemeId(value: string | null): value is ThemeId {
  return THEMES.some((theme) => theme.id === value)
}

/** 读取浏览器本地保存的风格，非法值回落到默认风格。 */
export function readStoredTheme(): ThemeId {
  const stored = window.localStorage.getItem(THEME_STORAGE_KEY)
  return isThemeId(stored) ? stored : DEFAULT_THEME
}

/** 把风格写到根元素，供 CSS 变量与明暗通用规则选择对应配色。 */
export function applyTheme(theme: ThemeId): void {
  const root = document.documentElement
  const option = THEMES.find((item) => item.id === theme)
  root.dataset.theme = theme
  root.dataset.scheme = option?.scheme ?? 'dark'
}
