import type { CacheStats } from '@/lib/types'

export interface Credit extends CacheStats {
  requests:number
  credits:number
  credit_samples:number
  credit_tokens:number
  credits_per_1m_tokens:number
}
export interface Usage extends Credit {
  errors:number
  prompt_tokens:number
  completion_tokens:number
  total_tokens:number
  avg_latency_ms:number
  avg_tokens_per_second:number
}
export interface UsageRow extends Usage {key:string;extra?:string;realm?:string}
export interface CreditRow extends Credit {key:string;nickname?:string;rate?:string;realm?:string}
export interface Point extends Usage { t:string;scope:'day'|'hour' }
export interface Snapshot {
  totals:Usage
  by_account:UsageRow[] | null
  by_model:UsageRow[] | null
  by_realm:UsageRow[] | null
  credit_by_account:CreditRow[] | null
  credit_by_model:CreditRow[] | null
  series:Point[] | null
  generated:string
  window_from?:string
  window_to?:string
  since?:string
  buckets:number
  file_bytes:number
}

export type Tick={
  time:number;label:string;input:number;output:number;total:number;cost:number|null;requests:number
}
const hour=3_600_000
// Bucket names are server wall times, not instants. UTC here gives a uniform axis
// without applying the user's local offset or DST a second time.
export function timeline(points:Point[],grouping?:string) {
  const data=points.map(p=>({p,time:Date.parse(p.t+(p.scope==='hour'?':00:00Z':'T00:00:00Z'))})).filter(d=>Number.isFinite(d.time)).sort((a,b)=>a.time-b.time)
  const span=data.length?data.at(-1)!.time-data[0].time:0
  const daily=data.some(({p})=>p.scope==='day') || grouping==='day' || span>hour*(grouping==='hour'?744:168)
  const step=daily?hour*24:hour
  const map=new Map<number,Tick>()
  for(const {p,time} of data){
    const key=Math.floor(time/step)*step
    const row=map.get(key) ?? {time:key,label:daily?p.t.slice(0,10):p.t.replace('T',' ')+':00',input:0,output:0,total:0,cost:null,requests:0}
    row.input+=p.prompt_tokens
    row.output+=p.completion_tokens
    row.total+=p.total_tokens
    row.requests+=p.requests
    if(p.credit_samples>0) row.cost=(row.cost??0)+p.credits
    map.set(key,row)
  }
  // Retain empty periods as gaps, including missing credit samples. Never join two distant points.
  const ticks:Tick[]=[]
  for(const row of map.values()) {
    const last=ticks.at(-1)
    if(last && row.time-last.time>step) ticks.push({time:last.time+step,label:'该时段无请求',input:0,output:0,total:0,cost:null,requests:0})
    ticks.push(row)
  }
  const peak=ticks.reduce<Tick|undefined>((best,t)=>!best||best.total<t.total?t:best,undefined)
  return {ticks,daily,peak,step,canShowHours:!data.some(({p})=>p.scope==='day')&&span<=744*hour}
}
