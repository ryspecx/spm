import { useEffect, useState } from 'react'
import type { TranslationKeys, ZxcvbnFactory } from '@zxcvbn-ts/core'

const LOWER = 'abcdefghijkmnopqrstuvwxyz'
const UPPER = 'ABCDEFGHJKLMNPQRSTUVWXYZ'
const DIGITS = '23456789'
const SYMBOLS = '!@#$%^&*()-_=+[]{}:,.?'

/** 使用 crypto.getRandomValues 做无偏随机取样。 */
function randomInt(max: number): number {
  const limit = Math.floor(0x100000000 / max) * max
  const buf = new Uint32Array(1)
  do {
    crypto.getRandomValues(buf)
  } while (buf[0] >= limit)
  return buf[0] % max
}

function pick(chars: string): string {
  return chars[randomInt(chars.length)]
}

/** 生成至少包含一类字符的随机口令。 */
export function generatePassword(length = 20): string {
  const pools = [LOWER, UPPER, DIGITS, SYMBOLS]
  const all = pools.join('')
  const chars: string[] = pools.map((pool) => pick(pool))
  while (chars.length < Math.max(length, pools.length)) {
    chars.push(pick(all))
  }
  for (let i = chars.length - 1; i > 0; i -= 1) {
    const j = randomInt(i + 1)
    ;[chars[i], chars[j]] = [chars[j], chars[i]]
  }
  return chars.join('')
}

export const MIN_MASTER_LENGTH = 12
export const MIN_MASTER_SCORE = 2

// zxcvbn-ts 的反馈键直接译为中文，传入后 feedback 即返回中文文案。
const translations: TranslationKeys = {
  warnings: {
    straightRow: '键盘上同一排连续按键很容易被猜到。',
    keyPattern: '短键盘模式很容易被猜到。',
    simpleRepeat: '像 “aaa” 这样的重复字符很容易被猜到。',
    extendedRepeat: '像 “abcabcabc” 这样的重复模式只比 “abc” 略难猜。',
    sequences: '像 “abc” 这样的常见字符序列很容易被猜到。',
    recentYears: '近年的年份很容易被猜到。',
    dates: '日期很容易被猜到。',
    topTen: '这是被大量使用的口令。',
    topHundred: '这是常见口令。',
    common: '这是常见口令。',
    similarToCommon: '与常见口令相似。',
    wordByItself: '单个单词很容易被猜到。',
    namesByThemselves: '单个姓名或姓氏很容易被猜到。',
    commonNames: '常见姓名和姓氏很容易被猜到。',
    userInputs: '不应包含任何个人或页面相关信息。',
    pwned: '该口令已在互联网数据泄露中暴露。',
  },
  suggestions: {
    l33t: '避免可预测的字符替换，例如用 “@” 代替 “a”。',
    reverseWords: '避免常见单词的倒序拼写。',
    allUppercase: '部分字母大写即可，不要全部大写。',
    capitalization: '除首字母外，再大写一些字母。',
    dates: '避免与你相关的日期和年份。',
    recentYears: '避免使用近年的年份。',
    associatedYears: '避免使用与你相关的年份。',
    sequences: '避免常见字符序列。',
    repeated: '避免重复的单词和字符。',
    longerKeyboardPattern: '使用更长的键盘模式，并多次改变输入方向。',
    anotherWord: '加入更多不常见的单词。',
    useWords: '使用多个单词，但避免常见短语。',
    noNeed: '无需符号、数字或大写字母也能创建强口令。',
    pwned: '如果你在别处使用过该口令，请更换。',
  },
  timeEstimation: {
    ltSecond: '不到一秒',
    second: '{base} 秒',
    seconds: '{base} 秒',
    minute: '{base} 分钟',
    minutes: '{base} 分钟',
    hour: '{base} 小时',
    hours: '{base} 小时',
    day: '{base} 天',
    days: '{base} 天',
    month: '{base} 个月',
    months: '{base} 个月',
    year: '{base} 年',
    years: '{base} 年',
    centuries: '数个世纪',
  },
}

export type Strength = {
  score: 0 | 1 | 2 | 3 | 4
  label: string
  bits: number
  warning: string
  suggestions: string[]
}

const LABELS: readonly string[] = ['极弱', '偏弱', '一般', '较强', '很强']
const LOG2_OF_10 = Math.LN10 / Math.LN2
const EMPTY_STRENGTH: Strength = { score: 0, label: LABELS[0], bits: 0, warning: '', suggestions: [] }

let zxcvbn: ZxcvbnFactory | null = null
let loadPromise: Promise<void> | null = null

export function isZxcvbnReady(): boolean {
  return zxcvbn !== null
}

/**
 * zxcvbn 核心与字典体积较大（约 1.9 MB），仅在需要评估强度时按需动态加载，
 * 不打入首屏 bundle。多次调用复用同一个 Promise，已加载则立即返回。
 */
export function loadZxcvbn(): Promise<void> {
  if (zxcvbn) return Promise.resolve()
  if (!loadPromise) {
    loadPromise = (async () => {
      const [{ ZxcvbnFactory: Factory }, common, en] = await Promise.all([
        import('@zxcvbn-ts/core'),
        import('@zxcvbn-ts/language-common'),
        import('@zxcvbn-ts/language-en'),
      ])
      zxcvbn = new Factory({
        translations,
        graphs: common.adjacencyGraphs,
        dictionary: { ...common.dictionary, ...en.dictionary },
      })
    })()
  }
  return loadPromise
}

/** 评估口令强度；字典未加载或口令为空时返回空结果（不报错）。 */
export function estimateStrength(password: string): Strength {
  if (!password || !zxcvbn) return { ...EMPTY_STRENGTH }
  const result = zxcvbn.check(password)
  return {
    score: result.score,
    label: LABELS[result.score] ?? LABELS[0],
    bits: Math.max(0, Math.round(result.guessesLog10 * LOG2_OF_10)),
    warning: result.feedback.warning ?? '',
    suggestions: result.feedback.suggestions,
  }
}

/** 渲染期同步判断口令是否可提交：字典未就绪前一律返回 false。 */
export function isPasswordAcceptable(password: string): boolean {
  if (!password || !zxcvbn) return false
  if (runeLength(password) < MIN_MASTER_LENGTH) return false
  return estimateStrength(password).score >= MIN_MASTER_SCORE
}

/** 与后端一致地按 Unicode 码点计数。 */
export function runeLength(value: string): number {
  return [...value].length
}

/** 提交前校验：先确保字典加载完成，再给出准确结论。 */
export async function validateMasterPassword(password: string): Promise<string> {
  if (!password) return '请输入主密码'
  if (runeLength(password) < MIN_MASTER_LENGTH) {
    return `主密码至少 ${MIN_MASTER_LENGTH} 个字符`
  }
  await loadZxcvbn()
  const strength = estimateStrength(password)
  if (strength.score < MIN_MASTER_SCORE) {
    return strength.warning || '主密码强度不足，请使用更复杂或更长的口令'
  }
  return ''
}

/**
 * 在组件内挂载强度评估：enabled 为 true 时才触发字典加载，
 * 加载完成后自动重算并把 ready 置为 true。
 */
export function useStrength(password: string, enabled = true): Strength & { ready: boolean } {
  const [ready, setReady] = useState(isZxcvbnReady)
  useEffect(() => {
    if (!enabled) return
    let active = true
    loadZxcvbn().then(() => {
      if (active) setReady(true)
    })
    return () => {
      active = false
    }
  }, [enabled])
  return { ...estimateStrength(password), ready }
}
