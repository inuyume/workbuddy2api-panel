import type { Filters } from './search'

export const ranges = {
  today:'今天', '24':'近 24 小时', '72':'近 3 天', '168':'近 7 天', '720':'近 30 天', '0':'全部历史', custom:'自定义',
}
export type Range = keyof typeof ranges
export function localInput(date: Date) {
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0,16)
}
export function rangeQuery(filters: Filters, endpoint: 'usage' | 'logs', now = new Date()) {
  const {range = '72',from,to} = filters
  const midnight = new Date(now).setHours(0,0,0,0)
  const params = new URLSearchParams()
  const seconds = (ms: number) => String(Math.floor(ms/1000))
  if (range === 'custom') {
    const start = from && Date.parse(from), end = to && Date.parse(to)
    if ((!start && !end) || (from && !start) || (to && !end) || (start && end && start > end)) return null
    if (start) params.set('from', seconds(start))
    if (end) params.set('to', seconds(end))
  } else if (range === 'today') params.set('from',seconds(midnight))
  // /usage defaults to 72 hours, so "all" must explicitly send hours=0.
  else if (endpoint === 'usage') params.set('hours',range)
  else if (range !== '0') params.set('from',seconds(now.getTime() - Number(range)*3600000))
  return params
}
