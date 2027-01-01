import {useMutation} from '@tanstack/react-query'
import {Link} from '@tanstack/react-router'
import {CalendarClock, ChevronDown, ChevronRight, RefreshCw} from 'lucide-react'
import {Button,buttonVariants} from '@/components/ui/button'
import {Card,CardContent,CardHeader,CardTitle} from '@/components/ui/card'
import {Spinner} from '@/components/ui/spinner'
import {notify,post,refreshAccounts} from '@/lib/api'
import {dateLabel,fmt,percent,timestamp} from '@/lib/format'
import type {Overview} from '@/lib/types'
import {nameOf,usePreferences} from '@/stores/preferences'
import {creditSummary} from './balance'

export function CreditBar({balance,soon,capacity=balance,small}:{balance:number;soon:number;capacity?:number;small?:boolean}) {
  const width=(amount:number)=>`${amount*100/Math.max(1,balance,capacity)}%`
  return <div className="credit-track" data-small={small||undefined} role="img"
    aria-label={`剩余 ${fmt(balance)} 积分，其中 ${fmt(soon)} 即将到期`}>
    {balance>soon && <span style={{width:width(balance-soon)}}/>}
    {soon>0 && <span data-soon style={{width:width(soon)}}/>}
  </div>
}

export function CreditOverview({overview}:{overview:Overview}) {
  const remarks=usePreferences(s=>s.remarks)
  const refresh=useMutation({mutationFn:()=>post<{failed?:number}>('balance_all'),onSuccess:({failed})=>{
    refreshAccounts()
    if(failed) notify(`${failed} 个账号刷新失败，已保留上次余额`,'warning')
    else notify('余额已刷新')
  }})
  const {rows,balance,soon,unlimited,period,firstDate}=creditSummary(overview.accounts??[],overview.expiring_soon_sec)
  const finite=rows.length>unlimited
  return <Card className="credit-overview">
    <CardHeader className="flex flex-wrap items-center justify-between gap-1 sm:gap-2">
      <CardTitle><h2>账户积分</h2></CardTitle>
      <div className="toolbar">
        <span className="note hidden sm:inline">{timestamp(overview.balance_refreshed_at)?`上次刷新 ${dateLabel(overview.balance_refreshed_at)}`:'本地余额快照'}</span>
        {rows.length>0 && <Button variant="outline" disabled={refresh.isPending} onClick={()=>refresh.mutate()}>
          {refresh.isPending?<Spinner data-icon="inline-start"/>:<RefreshCw aria-hidden data-icon="inline-start"/>}{refresh.isPending?'刷新中…':'刷新余额'}
        </Button>}
        <Link className={buttonVariants({variant:'ghost',className:'min-h-11 sm:min-h-8'})} to={rows.length?'/packages':'/accounts'}>
          {rows.length?'积分构成':'添加账号'}<ChevronRight aria-hidden data-icon="inline-end"/>
        </Link>
      </div>
    </CardHeader>
    <CardContent className="grid gap-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="credit-total">
          <strong>{finite?fmt(balance):unlimited?'不限量':'—'}</strong>
          <span className="note">{!rows.length?'添加账号后显示余额':`${finite?'剩余积分，':''}共 ${rows.length} 个账号`}{finite && unlimited>0 && `（含 ${unlimited} 个不限量）`}</span>
        </div>
        {firstDate && <span className="flex items-center gap-1.5 text-sm text-warning"><CalendarClock className="size-4" aria-hidden/>最近到期 {firstDate}</span>}
      </div>
      {finite && <>
        <CreditBar balance={balance} soon={soon}/>
        <div className="credit-legend flex flex-wrap justify-between gap-2">
          <span className="credit-label">普通积分 <b>{fmt(balance-soon)}</b></span>
          <span className="credit-label" data-soon>{period}内到期 <span><b className="text-warning">{fmt(soon)}</b>{balance>0 && <span className="note"> ({percent(soon,balance)})</span>}</span></span>
        </div>
      </>}
      {rows.length>0 && <details className="group border-t">
        <summary className="flex min-h-11 items-center gap-2 pb-0 text-sm"><ChevronDown aria-hidden className="size-4 group-open:rotate-180"/>按账号查看余额<span className="note ml-auto">临期优先</span></summary>
        <ul className="mt-2 divide-y">{rows.map(row=><li key={row.account.uid} className="credit-row">
          <div className="min-w-0 wrap-anywhere">{nameOf(remarks,row.account.uid,row.account.nickname)}{row.account.disabled?'（已禁用）':row.account.paused?'（已暂停）':''}</div>
          {!row.unlimited && <CreditBar {...row} capacity={row.account.credits_total} small/>}
          <div className="text-right sm:col-start-3"><b>{row.unlimited?'不限量':`${fmt(row.balance)} 积分`}</b>
            {row.soon>0 && <div className="text-xs text-warning">{fmt(row.soon)} 临期{row.date && `，最早 ${row.date.slice(5)}`}</div>}
          </div>
        </li>)}</ul>
        <p className="note mt-2">灰色表示已用额度。{timestamp(overview.balance_refreshed_at)?`上次刷新 ${dateLabel(overview.balance_refreshed_at)}`:'当前显示本地快照。'}</p>
      </details>}
    </CardContent>
  </Card>
}
