import type {Account, Identity} from '@/lib/types'
import {dateLabel, duration, timestamp} from '@/lib/format'

export function statusOf(a:Account,now=Date.now()) {
  if(a.needs_login) return {kind:'disabled',label:'需重新登录',tone:'destructive'} as const
  if(a.disabled) return {kind:'disabled',label:'已禁用',tone:'destructive'} as const
  if(a.paused) return {kind:'paused',label:'已暂停选号',tone:'secondary'} as const
  const breaker=(timestamp(a.breaker_until)-now)/1000, degraded=(timestamp(a.degrade_until)-now)/1000
  const remaining=a.cool_remaining_sec??0
  const seconds=Math.max(remaining,breaker,degraded)
  const reason=breaker>Math.max(remaining,degraded)?'熔断':degraded>remaining?'连败降权':a.cool_kind==='hard_credit'?'积分冷却':'限流冷却'
  if(seconds>0||a.cooling) return {kind:'cooling',label:seconds>0?`${reason} ${duration(seconds)}`:reason,tone:'warning'} as const
  return {kind:'healthy',label:'可用',tone:'success'} as const
}

export function tokenExpiry(seconds?:number,now=Date.now()) {
  if(!seconds || seconds<=0) return null
  const end=seconds*1000,remaining=(end-now)/1000
  if(!Number.isFinite(new Date(end).getTime())) return null
  return {near:remaining<86400, title:dateLabel(new Date(end).toISOString()),
    label:remaining<=0?'访问凭证已过期':`凭证 ${duration(remaining)}后到期`}
}

export function limitText(row:NonNullable<Account['rate_limited_models']>[number],now=Date.now()) {
  const until=timestamp(row.until), reset=timestamp(row.reset_at)
  const retry=until || reset
  if(row.kind==='model_unavailable') return retry>now?`当前不可用，${duration((retry-now)/1000)} 后重试`:'等待重新探测'
  if(until && reset && until<reset) return `网关 ${dateLabel(row.until)} 起重试，上游 ${dateLabel(row.reset_at)} 重置`
  return retry?`预计 ${dateLabel(reset?row.reset_at:row.until)} 恢复`:'重置时间未知'
}

export interface Compensation extends Identity {
  skip?:string;error?:string;status?:{active:boolean;claimed:boolean;credit_num:number;end_time?:string}
}
export function pending(row:Compensation) {
  return !!(!row.skip && !row.error && row.status?.active && !row.status.claimed && row.status.credit_num>0)
}
export function deadline(end?:string, now=Date.now()) {
  const time=timestamp(end?.replace(' ','T'))
  if(!time) return {label:end||'无截止信息',urgent:false}
  const seconds=(time-now)/1000
  return {label:seconds>0?`剩余 ${duration(seconds)}`:'已截止',urgent:seconds<=48*3600}
}
