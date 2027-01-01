import { lazy, Suspense } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { ArrowDownToLine, ArrowUpFromLine, CircleCheck, Coins, Layers3, Send } from 'lucide-react'
import { get, overviewQuery } from '@/lib/api'
import { compact, dateLabel, fmt, latency, percent, region, cacheRate } from '@/lib/format'
import { useFilters } from '@/lib/search'
import { rangeQuery } from '@/lib/range'
import { nameOf, usePreferences } from '@/stores/preferences'
import { TimeRange } from '@/components/time-range'
import { DataTable } from '@/components/data-table'
import { Loading, NoData, Problem, Refresh, Section, Segments, Stats } from '@/components/common'
import { Skeleton } from '@/components/ui/skeleton'
import { buttonVariants } from '@/components/ui/button'
import type { Credit, Snapshot, UsageRow } from './data'
import {CreditOverview} from './credit-overview'

const Trends=lazy(()=>import('./trends'))
const rate=(t:Credit)=>t.credit_samples>0 && t.credit_tokens>0 ? fmt(t.credits_per_1m_tokens):'—'
const dimensions={model:'按模型',account:'按账号',realm:'按域'}

function Rankings({rows,title,type,total}:{rows:UsageRow[];title:string;type:'account'|'model';total:number}) {
  const remarks=usePreferences(s=>s.remarks)
  const top=rows.slice().sort((a,b)=>b.total_tokens-a.total_tokens).slice(0,5)
  return <Section title={title} tools={<span className="note">Token 占比</span>}>
    <ol className="ranking" data-kind={type}>{top.map((row,i)=>{
      const label=type==='account'?nameOf(remarks,row.key,row.extra):row.key
      return <li key={row.key}><span className="note">{i+1}</span>
        <div className="min-w-0"><div className="truncate" title={label}>{label}</div>
          <div className="rank-track"><div style={{width:percent(row.total_tokens,total)||'0%'}}/></div></div>
        <strong title={fmt(row.total_tokens)}>{compact(row.total_tokens)}</strong>
        <span className="note text-right">{percent(row.total_tokens,total)}</span>
      </li>})}</ol>{!top.length && <NoData/>}
  </Section>
}

function Details({data}:{data:Snapshot}) {
  const [filters,update]=useFilters(), remarks=usePreferences(s=>s.remarks)
  const dim=filters.tab==='realm'||filters.tab==='account'?filters.tab:'model'
  const model=filters.detail!=='account'
  const t=data.totals
  const label=dim==='realm'?'域':dim==='account'?'账号':'模型'
  const display=(r:UsageRow)=>dim==='realm'?region(r.key):dim==='account'?nameOf(remarks,r.key,r.extra):r.key
  return <>
    <Section title="用量明细" description="每次上游尝试单独计数，包含失败与重试。" tools={<Segments label="用量维度" value={dim} items={dimensions} onChange={tab=>update({tab})}/>}>
      <DataTable id="usage" label="用量明细" rows={data[`by_${dim}`] ?? []} initialSort="-合计 Token" columns={[
        {title:label,value:display,cell:r=><div>{display(r)}{dim==='account' && <div className="note">{region(r.realm)} · {r.key.slice(0,8)}</div>}</div>},
        {title:'调用',value:r=>r.requests,align:'right',cell:r=>fmt(r.requests)},
        {title:'失败',value:r=>r.errors,align:'right'},
        {title:'输入',value:r=>r.prompt_tokens,align:'right',cell:r=>fmt(r.prompt_tokens)},
        {title:'输出',value:r=>r.completion_tokens,align:'right',cell:r=>fmt(r.completion_tokens)},
        {title:'合计 Token',value:r=>r.total_tokens,align:'right',cell:r=><strong>{fmt(r.total_tokens)}</strong>},
        {title:'平均延迟',value:r=>r.avg_latency_ms,align:'right',cell:r=>latency(r.avg_latency_ms)},
        {title:'输出速率',value:r=>r.avg_tokens_per_second,align:'right',cell:r=>r.avg_tokens_per_second?`${r.avg_tokens_per_second.toFixed(1)} t/s`:'—'},
      ]}/>
    </Section>
    <Section title="积分扣除明细" description="只按同时记录了积分与 Token 的样本折算单价。" tools={<Segments label="积分维度" value={model?'model':'account'} items={{model:'按模型',account:'按账号'}} onChange={detail=>update({detail})}/> }>
      <div className="toolbar mb-3 gap-x-5"><span>每百万 Token <b>{rate(t)}</b> 积分</span><span className="note">积分记录 {fmt(t.credit_samples)} 次</span><span className="note">匹配 {fmt(t.credit_tokens)} Token</span></div>
      <DataTable id="credits" label="积分扣除明细" rows={(model?data.credit_by_model:data.credit_by_account) ?? []} empty="暂无积分扣除记录" columns={[
        {title:model?'模型':'账号',value:r=>model?r.key:nameOf(remarks,r.key,r.nickname)},
        {title:model?'倍率':'域',value:r=>model?r.rate||'未知':region(r.realm)},
        {title:'调用',align:'right',value:r=>r.requests},
        {title:'扣除积分',align:'right',value:r=>r.credits,cell:r=>fmt(r.credits)},
        {title:'样本 Token',align:'right',value:r=>r.credit_tokens,cell:r=>fmt(r.credit_tokens)},
        {title:'积分 / 1M',align:'right',value:r=>r.credits_per_1m_tokens,cell:rate},
        {title:'缓存命中率',align:'right',cell:r=><span title={`命中 ${fmt(r.cache_hit_tokens??0)} / 未命中 ${fmt(r.cache_miss_tokens??0)}`}>{cacheRate(r)}</span>},
      ]}/>
    </Section>
  </>
}

function Dashboard({data,hasAccounts}:{data:Snapshot;hasAccounts:boolean}) {
  const t=data.totals
  return <>
    <Stats items={[
      {label:'总 Token',value:<span title={fmt(t.total_tokens)}>{compact(t.total_tokens)}</span>,note:<span className="flex flex-wrap items-center gap-1"><ArrowDownToLine aria-label="输入" className="size-3"/>{compact(t.prompt_tokens)} <ArrowUpFromLine aria-label="输出" className="ml-1 size-3"/>{compact(t.completion_tokens)}</span>},
      {label:'调用次数',value:fmt(t.requests),note:`失败 ${fmt(t.errors)} 次`},
      {label:'尝试成功率',value:percent(t.requests-t.errors,t.requests),note:`平均延迟 ${latency(t.avg_latency_ms)}`},
      {label:'扣除积分',value:t.credit_samples?fmt(t.credits):'—',note:`缓存命中率 ${cacheRate(t)}`},
    ].map((item,i)=>{const Icon=[Layers3,Send,CircleCheck,Coins][i];return {...item,label:<><Icon aria-hidden className="size-4"/>{item.label}</>,key:item.label}})}/>
    {!hasAccounts && !t.requests ? <Section title="开始记录用量"><NoData title="还没有接入账号">添加账号并发起首次调用后，这里会显示 Token 趋势和积分消耗。</NoData><div className="flex justify-center"><Link className={buttonVariants()} to="/accounts">前往账号池</Link></div></Section>:
      <Suspense fallback={<Skeleton className="h-[490px]"/>}><Trends points={data.series??[]}/></Suspense>}
    {t.requests>0 && <div className="pair">
      <Rankings title="模型用量排行" type="model" rows={data.by_model??[]} total={t.total_tokens}/>
      <Rankings title="账号用量排行" type="account" rows={data.by_account??[]} total={t.total_tokens}/>
    </div>}
    <Details data={data}/>
    <p className="note">{data.since && `数据始于 ${data.since.replace('T',' ')}，`}{fmt(data.buckets)} 个统计分桶</p>
  </>
}

export default function UsagePage(){
  const {data:overview}=useQuery(overviewQuery)
  const [filters]=useFilters()
  const params=rangeQuery(filters,'usage')?.toString()
  const query=useQuery({queryKey:['usage',params],enabled:params!==undefined,queryFn:({signal})=>get<Snapshot>(`usage?${params}`,signal)})
  const d=query.data
  return <>
    {overview && <CreditOverview overview={overview}/>}
    <div className="page-head"><div className="toolbar"><TimeRange/>{params!==undefined && <Refresh query={query}/>}</div>
      {d && <span className="note">{(d.window_from||d.window_to) && `${d.window_from?dateLabel(d.window_from):'起始'} 至 ${d.window_to?dateLabel(d.window_to):'现在'}　`}更新于 {dateLabel(d.generated,'time')}</span>}
    </div>
    {params!==undefined && (query.error?<Problem error={query.error} retry={query.refetch}/>:d?<Dashboard data={d} hasAccounts={!!overview?.total}/>:<Loading/>)}
  </>
}
