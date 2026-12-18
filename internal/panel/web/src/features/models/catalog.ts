import type {ModelLock,RequestEvent} from '@/lib/types'
import {matches} from '@/lib/format'
import type { Filters } from '@/lib/search'

export interface Model {
  id:string; name?:string; vendor?:string; description?:string; tags?:string[]; credits?:string
  default_effort?:string; supported_efforts?:string[]; can_disable_thinking?:boolean
  supports_reasoning?:boolean; supports_images?:boolean; supports_tool_call?:boolean; is_default?:boolean
  context_length?:number; max_output_tokens?:number
  promo_factor?:number; promo_credits?:string; promo_label?:string; promo_note?:string
}
export interface Probe { claimed?:number; measured?:number; verdict?:string; note?:string; tested_at?:string }

export function price(m:Model) {
  const rate=parseFloat(String(m.promo_credits || m.credits || '').replace(/[^\d.]/g,''))
  return Number.isFinite(rate)? rate:undefined
}

export function matchesModel(m:Model,{q,realm,cap,effort,promo}:Filters) {
  if(q && !matches([m.id,m.name,m.vendor,m.description,...m.tags??[]].join(' '), q)) return false
  if(realm && !m.id.startsWith(realm+':')) return false
  if(cap==='tool'&&!m.supports_tool_call || cap==='vision'&&!m.supports_images || cap==='reasoning'&&!m.supports_reasoning || cap==='default'&&!m.is_default) return false
  if(effort && !(effort==='off'?m.can_disable_thinking:m.supported_efforts?.includes(effort))) return false
  if(promo==='free' && m.promo_factor!==0 || promo==='discount' && !(m.promo_factor && m.promo_factor>0)) return false
  return promo!=='promo' || m.promo_factor!=null || !!m.promo_label
}

export function availability(id:string,locks:ModelLock[],recent:RequestEvent[]) {
  const [realm,...rest]=id.split(':')
  const lock=locks.find(l=>l.realm===realm && l.model===rest.join(':'))
  if(lock){
    if(lock.state==='partial') return '部分可用'
    if(lock.state==='starved') return '账号暂不可用'
    if(/11158|not allowed for user type/i.test(lock.reason||'')) return '无权限'
    if(/11102|service info not found/i.test(lock.reason||'')) return '上游无此模型'
    return '限流 / 不可用'
  }
  const ev=recent.find(e=>e.model===id)
  if(!ev) return '待验证'
  if(ev.outcome==='success'||(!ev.outcome && ev.status>=200 && ev.status<300)) return '可用'
  return ev.status===429?'限流':ev.status>=500?'上游错误':'最近失败'
}
