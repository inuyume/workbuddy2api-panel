import type {Account, CreditPackage, PackageAccount} from '@/lib/types'
import { timestamp } from '@/lib/format'

const dayMs=86_400_000
export function expiryTime(p:CreditPackage) {
  if(p.expires_at && p.expires_at>0) return p.expires_at
  const raw=p.end_time?.replace(' ','T')
  if(!raw) return Infinity
  const iso=raw.length===10?raw+'T00:00:00':raw
  return timestamp(/Z$|[+-]\d\d:\d\d$/.test(iso)?iso:iso+'+08:00') || Infinity
}

export function detailGroups(packs:CreditPackage[],order:string,limit=5) {
  const sorted=packs.slice().sort((a,b)=>(order==='size_desc'?b.size-a.size:0)||expiryTime(a)-expiryTime(b)||b.size-a.size)
  const active=sorted.filter(p=>p.remain>0)
  const n=limit>0?Math.floor(limit):5
  return {visible:active.slice(0,n),rest:active.slice(n),used:sorted.filter(p=>p.remain<=0)}
}

export function distribution(accounts:PackageAccount[], now:number) {
  const days=new Map<number,Map<string,number>>()
  for(const account of accounts){
    if(account.error || !Number.isFinite(account.remain)) continue
    // Cap repeated package rows at the reported balance. Missing expiry is not a deadline.
    let balance=account.remain
    for(const pack of account.packages??[]){
      const amount=Math.min(balance,pack.remain)
      if(!(amount>0)) continue
      balance-=amount
      const daysLeft=Math.max(0,Math.ceil((expiryTime(pack)-now)/dayMs))
      if(!Number.isFinite(daysLeft)) continue
      const parts=days.get(daysLeft)??new Map<string,number>()
      parts.set(account.uid,(parts.get(account.uid)??0)+amount)
      days.set(daysLeft,parts)
    }
  }
  return Array.from(days,([day,parts])=>({day,parts,total:[...parts.values()].reduce((a,b)=>a+b,0)})).sort((a,b)=>a.day-b.day)
}

function batches(a:Account|PackageAccount) {
  if('packages' in a) return (a.packages??[]).map(p=>({date:p.end_time?.slice(0,10)??'',remain:p.remain}))
  if(a.credits_expiry_buckets?.length) return a.credits_expiry_buckets
  const at=timestamp(a.credits_earliest_expiry)
  return at?[{date:new Intl.DateTimeFormat('sv-SE').format(at),remain:a.credits_earliest_remaining??0}]:[]
}

export function expiryRows(list:(Account|PackageAccount)[],now=new Date()) {
  const midnight=new Date(now).setHours(0,0,0,0)
  return list.map(a=>{
    const sums=new Map<string,number>()
    for(const {date,remain} of batches(a)) if(remain>0 && date) sums.set(date,(sums.get(date)??0)+remain)
    const rows=Array.from(sums,([date,remain])=>({date,remain,days:Math.round((Date.parse(date+'T00:00:00')-midnight)/dayMs)}))
      .filter(p=>p.days>=0).sort((x,y)=>x.days-y.days)
    const first=rows[0]
    return {uid:a.uid,name:a.nickname||a.uid.slice(0,8),error:'error' in a?a.error:undefined,rows,first,
      partial:'credits' in a && !a.credits_expiry_buckets?.length,
      daily:first?Math.ceil(first.remain/Math.max(1,first.days)):0,
      week:rows.reduce((sum,p)=>sum+(p.days<=7?p.remain:0),0)}
  }).sort((a,b)=>(a.first?.days??Infinity)-(b.first?.days??Infinity)||(a.first?a.name.localeCompare(b.name):0))
}
