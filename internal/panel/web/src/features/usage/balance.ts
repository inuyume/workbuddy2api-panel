import {timestamp} from '@/lib/format'
import type {Account} from '@/lib/types'

export const defaultWindow = 7 * 86400

// 企业无限额度的 credits 是调度哨兵，不是可累加的余额。临期积分是余额的子集。
export function accountCredit(account:Account, seconds=defaultWindow, now=Date.now()) {
  const unlimited=account.credits_total===-1
  const balance=unlimited?0:Math.max(0,account.credits || 0)
  const cutoff=now+(seconds || defaultWindow)*1000
  const detailed=!!account.credits_expiry_buckets?.length
  const batches=detailed ? account.credits_expiry_buckets! : [{
    date:account.credits_earliest_expiry?.slice(0,10)??'', expires_at:account.credits_earliest_expiry,
    remain:account.credits_earliest_remaining??0,
  }]
  let first=Infinity, amount=0, date='', expired=false
  for (const batch of batches) {
    const time=timestamp(batch.expires_at)||Date.parse(batch.date+'T23:59:59+08:00')
    if(time<=now && batch.remain>0) expired=true
    if (!(time>now && time<=cutoff && batch.remain>0)) continue
    amount+=batch.remain
    if(time<first) { first=time;date=batch.date||batch.expires_at?.slice(0,10)||'' }
  }
  // 窗口调整后按现有批次重算；仅在边界日部分到期时采用服务端逐包计算的精确值。
  const reported=account.credits_expiring
  const edgeDate=new Date(cutoff+8*3600000).toISOString().slice(0,10)
  const partialDay=detailed && reported!=null && reported>0 && reported<amount && batches.some(b=>b.date===edgeDate)
  const fallback=!detailed && (!timestamp(account.credits_earliest_expiry)||amount>0)
  const soon=Math.min(balance,Math.max(0,seconds && !expired && (partialDay||fallback)?reported??amount:amount))
  return {account,unlimited,balance,soon,date:soon?date:'',first:soon?first:Infinity}
}

export function creditSummary(accounts:Account[], seconds?:number, now=Date.now()) {
  const rows=accounts.map(a=>accountCredit(a,seconds,now)).sort((a,b)=>a.first-b.first || b.soon-a.soon || b.balance-a.balance)
  let balance=0,soon=0,unlimited=0
  for(const row of rows){
    balance+=row.balance
    soon+=row.soon
    if(row.unlimited) unlimited++
  }
  const window=seconds || defaultWindow
  const period=window%86400===0?`${window/86400} 天`:window%3600===0?`${window/3600} 小时`:window%60===0?`${window/60} 分钟`:`${window} 秒`
  return {rows,balance,soon,unlimited,period,firstDate:rows[0]?.date}
}
