import type {RequestEvent} from '@/lib/types'
import {fmt, matches} from '@/lib/format'

export interface LogEntry {ts:string;text:string;ch:string}
export interface CreditEntry {time:string;account?:string;uid?:string;delta:number;before:number;after:number}

export function requestMatches(e:RequestEvent,query='',outcome='') {
  return (!outcome || e.outcome===outcome) && matches([e.model,e.account,e.client_ip,e.user_agent,e.request_id].join(' '),query)
}
export function signed(value:number) {
  const n=Number(value)
  return Number.isFinite(n)?`${n>0?'+':n<0?'−':''}${fmt(Math.abs(n))}`:'—'
}
export const tokenCount=(e:RequestEvent)=>e.total_tokens || (e.prompt_tokens??0)+(e.completion_tokens??0)
