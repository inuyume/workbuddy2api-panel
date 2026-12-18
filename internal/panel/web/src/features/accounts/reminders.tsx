import {useMutation, useQuery} from '@tanstack/react-query'
import {Button} from '@/components/ui/button'
import {Badge} from '@/components/ui/badge'
import {Problem,Refresh,Section} from '@/components/common'
import {accountPath,get,notify,packagesQuery,post,refreshAccounts} from '@/lib/api'
import {dateLabel,fmt,duration} from '@/lib/format'
import type {Overview} from '@/lib/types'
import {nameOf,usePreferences} from '@/stores/preferences'
import {expiryRows} from '@/features/packages/expiry'
import {deadline,pending,type Compensation} from './state'

export function Expiry({overview}:{overview:Overview}) {
  // The overview has local snapshots. Only a deliberate check contacts the upstream service.
  const query=useQuery({...packagesQuery,enabled:false})
  const {remarks,folded,toggleExpiry}=usePreferences()
  const fresh=query.data && !query.error && Date.now()-query.dataUpdatedAt<120000
  const rows=expiryRows(fresh?query.data!.accounts??[]:overview.accounts??[])
  const interval=overview.balance_refresh_sec
  const note=fresh?`明细查询于 ${dateLabel(new Date(query.dataUpdatedAt).toISOString())}`:
    interval>0?`本地快照，每 ${duration(interval)} 刷新，上次更新 ${dateLabel(overview.balance_refreshed_at)}`:'本地快照，未开启后台余额刷新'
  return <Section title="积分到期提醒" description={note} tools={<>
    <Button variant="ghost" aria-expanded={!folded} onClick={toggleExpiry}>{folded?'展开':'收起'}</Button>
    <Refresh query={query}>检查</Refresh></>}>
    {query.error && <Problem error={query.error} title="查询明细失败，当前显示快照"/>}
    {!folded && <ul className="divide-y">{rows.map(({uid,name,error,first,rows:batches,daily,week,partial})=><li key={uid} className="toolbar py-2.5">
      <b className="mr-2 wrap-anywhere">{nameOf(remarks,uid,name)}</b>
      {error?<span className="text-destructive">查询失败：{error}</span>:first?<>
        <Badge variant={first.days<=3?'destructive':first.days<=7?'warning':'secondary'}>{first.days===0?'今天':first.days===1?'明天':first.date}到期</Badge>
        <span>{fmt(first.remain)} 积分</span><span className="note">日均需耗 ≥ {fmt(daily)}　{partial?'仅最早一批':`7 天内共 ${fmt(week)} 积分`}</span>
        {batches.length>1 && <details><summary>后续 {batches.length-1} 批</summary>{batches.slice(1).map(p=><p className="note" key={p.date}>{p.date} 到期 {fmt(p.remain)} 积分</p>)}</details>}
      </>:<span className="note">无近期到期批次</span>}
    </li>)}</ul>}
  </Section>
}

type Claim={result?:{claimed:boolean;credit?:number;error?:string;skip_msg?:string}; summary?:{claimed:number;credit:number;errored:number}}
export function CompensationNotice(){
  const query=useQuery({queryKey:['compensation'],queryFn:()=>get<{accounts:Compensation[]|null}>('compensation'),staleTime:300000})
  const claim=useMutation({mutationFn:(uid?:string)=>post<Claim>(uid?accountPath(uid,'compensation'):'compensation_all'),
    onSuccess:({result,summary})=>{
      if(summary?.errored) notify(`${summary.errored} 个账号查询或领取失败，已领取 ${fmt(summary.credit)} 积分`,'warning')
      else if(result?.error) notify(result.error,'error')
      else if(summary?.claimed||result?.claimed) notify(`已领取 ${fmt(result?.credit??summary?.credit)} 积分`)
      else notify(result?.skip_msg||'当前无待领补偿','info')
      refreshAccounts();void query.refetch()
    }})
  if(query.error) return <Problem error={query.error} retry={query.refetch} title="官方补偿查询失败"/>
  const visible=(query.data?.accounts??[]).filter(r=>r.error||r.status?.active)
  if(!visible.length) return null
  const eligible=visible.filter(pending),failures=visible.filter(r=>r.error)
  const total=eligible.reduce((sum,r)=>sum+(r.status?.credit_num??0),0)
  return <Section title="官方补偿" description={`${eligible.length} 个账号待领，共 ${fmt(total)} 积分${failures.length?`，${failures.length} 个账号查询失败`:''}`}
    tools={<><Refresh query={query}>检查</Refresh><Button disabled={claim.isPending||!eligible.length} onClick={()=>claim.mutate(undefined)}>全部领取</Button></>}>
    <ul className="grid gap-2">{visible.map(r=>{
      const dl=deadline(r.status?.end_time)
      return <li key={r.uid} className="toolbar"><b>{r.nickname||r.uid.slice(0,8)}</b>
        {r.error?<span className="wrap-anywhere text-destructive">查询失败：{r.error}</span>:<>
          <Badge variant={r.status?.claimed?'success':'secondary'}>{r.status?.claimed?'已领取':pending(r)?'待领取':'无需领取'}</Badge>{fmt(r.status?.credit_num)} 积分
          {pending(r)&&<><Badge variant={dl.urgent?'destructive':'outline'}>{dl.label}</Badge><Button size="sm" disabled={claim.isPending} onClick={()=>claim.mutate(r.uid)}>领取</Button></>}
        </>}
      </li>
    })}</ul>
  </Section>
}
