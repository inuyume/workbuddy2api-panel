import { useQuery } from '@tanstack/react-query'
import { Choice, Loading, NoData, Problem, Refresh, Section } from '@/components/common'
import { Badge } from '@/components/ui/badge'
import { Progress } from '@/components/ui/progress'
import { DataTable } from '@/components/data-table'
import { get, packagesQuery } from '@/lib/api'
import { dateLabel, fmt, region } from '@/lib/format'
import type { ConfigResponse, CreditPackage, PackageAccount } from '@/lib/types'
import { nameOf, usePreferences } from '@/stores/preferences'
import { detailGroups, distribution, expiryTime } from './expiry'

function Distribution({accounts}:{accounts:PackageAccount[]}) {
  const rows=distribution(accounts,Date.now())
  const peak=rows.reduce((max,row)=>Math.max(max,row.total),1)
  const entries=accounts.filter(a=>!a.error).sort((a,b)=>a.uid.localeCompare(b.uid))
  const colors=new Map(entries.map((a,i)=>[a.uid,`var(--chart-${i%5+1})`]))
  return <Section title="积分到期分布" description={`按剩余天数汇总，${accounts.length-entries.length} 个账号未获取余额。展开查看各账号的明细。`}>
    {rows.length?<div className="grid gap-2">{rows.map(({day,total,parts})=><details key={day}>
      <summary className="grid grid-cols-[4rem_1fr_5rem] items-center gap-3"><span>{day?`${day} 天`:'已到期'}</span>
        <span className="flex h-4 overflow-hidden rounded bg-muted">{[...parts].map(([uid,amount])=><span key={uid} style={{width:`${100*amount/peak}%`,background:colors.get(uid)}}/>)}</span>
        <b className="text-right">{fmt(total)}</b></summary>
      <div className="toolbar gap-x-6 px-2 py-1">{entries.filter(a=>parts.has(a.uid)).map(a=><span key={a.uid} className="note"><i className="mr-2 inline-block size-2 rounded-sm" style={{background:colors.get(a.uid)}}/>{a.nickname||a.uid}：{fmt(parts.get(a.uid))}</span>)}</div>
    </details>)}</div>:<NoData title="暂无带到期时间的积分"/>}
  </Section>
}

const sum=(packs:CreditPackage[],key:'remain'|'size')=>packs.reduce((total,p)=>total+p[key],0)
function PackRows({rows,uid}:{rows:CreditPackage[];uid:string}) {
  return <DataTable id={uid} rows={rows} label="积分包明细" columns={[
    {title:'来源',value:p=>p.name,cell:p=><div>{p.name || '未命名'}<div className="note">{p.package_code}</div></div>},
    {title:'面额',value:p=>p.size,align:'right'}, {title:'已用',value:p=>p.used,align:'right'}, {title:'剩余',value:p=>p.remain,align:'right'},
    {title:'发放时间',value:p=>p.created_at,cell:p=>dateLabel(p.created_at)},
    {title:'到期时间',value:expiryTime,cell:p=>Number.isFinite(expiryTime(p))?dateLabel(new Date(expiryTime(p)).toISOString()):'无到期时间'},
  ]}/>
}
function AccountPacks({account,limit}:{account:PackageAccount;limit?:number}) {
  const remarks=usePreferences(s=>s.remarks), sort=usePreferences(s=>s.sort)
  const {uid,packages,size,remain,error}=account
  const packs=packages??[]
  const groups=detailGroups(packs,sort,limit)
  const sources=new Map<string,CreditPackage[]>()
  for(const pack of packs){
    const key=`${pack.name} ${pack.package_code??''}`
    sources.set(key,[...sources.get(key)??[],pack])
  }
  return <Section title={nameOf(remarks,uid,account.nickname)} description={`${region(account.realm)} · ${uid}`} tools={!error && <b>{size===-1?'不限':`${fmt(remain)} / ${fmt(size)} 积分`}</b>}>
    {error?<Problem error={new Error(error)}/>:<div className="grid min-w-0 gap-3">
      {size>0 && <Progress aria-label="剩余积分比例" value={Math.min(100,Math.max(0,remain*100/size))}/>}
      {packs.length?<details><summary>积分来源对比（{sources.size}）</summary><dl className="info-list">{[...sources].map(([label,list])=><div key={label}><dt className="max-w-[60%] wrap-anywhere">{label}</dt><dd>{list.length} 个，剩余 {fmt(sum(list,'remain'))} / {fmt(sum(list,'size'))}</dd></div>)}</dl></details>:<NoData title="暂无积分包"/>}
      {groups.visible.length>0 && <PackRows uid={uid} rows={groups.visible}/>}
      {groups.rest.length>0 && <details><summary>其他可用包（{groups.rest.length}）　剩余 {fmt(sum(groups.rest,'remain'))} / {fmt(sum(groups.rest,'size'))}</summary><PackRows uid={uid+'-rest'} rows={groups.rest}/></details>}
      {groups.used.length>0 && <details><summary>已用完（{groups.used.length}）　共 {fmt(sum(groups.used,'size'))} 积分</summary><PackRows uid={uid+'-used'} rows={groups.used}/></details>}
    </div>}
  </Section>
}

export default function Packages(){
  const query=useQuery(packagesQuery)
  const limit=useQuery({queryKey:['package-limit'],queryFn:async()=> (await get<ConfigResponse>('config')).config.panel?.package_detail_limit ?? 5})
  const sort=usePreferences(s=>s.sort),setSort=usePreferences(s=>s.setSort)
  const accounts=query.data?.accounts??[]
  return <>
    <div className="page-head"><div className="toolbar"><Choice label="逐包排序" value={sort} items={{end_asc:'按到期时间',size_desc:'按面额大小'}} onChange={setSort}/><Refresh query={query}>刷新明细</Refresh></div>
      {query.dataUpdatedAt>0 && <span className="note">更新于 {dateLabel(new Date(query.dataUpdatedAt).toISOString())}</span>}
    </div>
    {query.isPending?<Loading/>:query.error?<Problem error={query.error} retry={query.refetch}/>:!accounts.length?<NoData title="暂无账号"/>:<>
      <Distribution accounts={accounts}/>
      <div className="toolbar"><h2>账号对比</h2><Badge variant="secondary">{accounts.length} 个账号</Badge></div>
      {accounts.map(account=><AccountPacks key={account.uid} account={account} limit={limit.data}/>)}
    </>}
  </>
}
