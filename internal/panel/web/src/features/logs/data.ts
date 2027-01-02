import type {RequestEvent} from '@/lib/types'
import {fmt, matches} from '@/lib/format'
import {rangeQuery} from '@/lib/range'
import type {Filters} from '@/lib/search'

export interface LogEntry {ts:string;text:string;ch:string}
export interface CreditEntry {time:string;account?:string;uid?:string;delta:number;before:number;after:number}
export interface TaskRun {started_at:string;finished_at?:string;account?:string;uid?:string;task_type:string;status:string;detail?:string}

// The limit belongs to the preview only. Both operations use the same range
// and server-side filters, including for historical accounts no longer in pool.
export function historyParams(kind:'tasks'|'requests',filters:Filters){
  const params=rangeQuery({...filters,range:filters.range??'0'},'logs')
  if(!params)return null
  if(kind==='tasks'){
    if(filters.taskAccount?.trim())params.set('account',filters.taskAccount.trim())
    if(filters.taskType)params.set('task_type',filters.taskType)
    if(filters.taskStatus)params.set('status',filters.taskStatus)
  }else{
    if(filters.q?.trim())params.set('q',filters.q.trim())
    if(filters.outcome)params.set('outcome',filters.outcome)
  }
  return params
}

export function requestMatches(e:RequestEvent,query='',outcome='') {
  return (!outcome || e.outcome===outcome) && matches([e.model,e.account,e.client_ip,e.user_agent,e.request_id,e.path,e.failure_kind,e.failure_reason].join(' '),query)
}
export function signed(value:number) {
  const n=Number(value)
  return Number.isFinite(n)?`${n>0?'+':n<0?'−':''}${fmt(Math.abs(n))}`:'—'
}
export const tokenCount=(e:RequestEvent)=>e.total_tokens || (e.prompt_tokens??0)+(e.completion_tokens??0)
