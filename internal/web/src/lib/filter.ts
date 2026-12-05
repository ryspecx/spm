import type { Entry } from '../types'

/**
 * 过滤条目：
 * - 输入关键词时执行全库搜索（不受当前分类限制），避免在其他分类下漏掉目标记录；
 * - 无关键词时按分类精确过滤，空字符串表示全部分类；
 * - 关键词去除首尾空白并忽略大小写，匹配标题、账号、邮箱、手机、分类；
 *   备注为按需拉取的敏感字段，不在列表搜索范围内。
 * - 结果按更新时间倒序（解析为时间戳比较，避免 RFC3339 小数位差异导致乱序）。
 */
export function filterEntries(entries: Entry[], query: string, category: string): Entry[] {
  const keyword = query.trim().toLowerCase()
  return entries
    .filter((entry) => (keyword || !category ? true : entry.category === category))
    .filter((entry) => {
      if (!keyword) return true
      const fields = [entry.title, entry.username, entry.email, entry.phone, entry.category]
      return fields.some((field) => field.toLowerCase().includes(keyword))
    })
    .sort((a, b) => {
      const diff = Date.parse(b.updatedAt) - Date.parse(a.updatedAt)
      return diff !== 0 ? diff : a.title.localeCompare(b.title, 'zh-CN')
    })
}
