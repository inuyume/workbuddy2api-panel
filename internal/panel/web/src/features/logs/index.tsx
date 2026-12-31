import { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Choice, FilterInput, Loading, Problem, Refresh, Section, Segments, Stats } from '@/components/common'
import { DataTable } from '@/components/data-table'
import { TimeRange } from '@/components/time-range'
import { get, metricsQuery } from '@/lib/api'
import { cacheRate, dateLabel, fmt, latency, timestamp } from '@/lib/format'
import { rangeQuery } from '@/lib/range'
import { useFilters } from '@/lib/search'
import type {Metrics, RequestEvent} from '@/lib/types'
import {requestMatches, signed, tokenCount, type CreditEntry, type LogEntry} from './data'

const outcomes:Record<string,string>={success:'成功',http_error:'HTTP 错误',stream_error:'流错误',interrupted:'中断'}
const channels:Record<string,string>={all:'全部',task:'任务',chat:'对话',sys:'系统'}
const limits={'100':'最近 100 条','300':'最近 300 条','1000':'最近 1000 条'}

function Requests({metrics}:{metrics:Metrics}){
  const [filters,update]=useFilters()
  const {range='0',from,to,limit=100}=filters
  const archive=metrics.archive.enabled
  const selected={range,from,to}
  const bounds=rangeQuery(selected,'logs')
  // The rolling start changes on every refresh. Keep only the preset in the cache key.
  const query=useQuery({queryKey:['request_logs',selected,limit],enabled:archive && !!bounds,refetchInterval:5000,
    queryFn:({signal})=>get<{entries:RequestEvent[]|null}>(`request_logs?${rangeQuery(selected,'logs')}&limit=${limit}`,signal)})
  const start=Number(bounds?.get('from'))*1000, end=Number(bounds?.get('to'))*1000
  const records=archive ? query.data?.entries??[] : (metrics.recent??[]).filter(e=>(!start || timestamp(e.time)>=start)&&(!end || timestamp(e.time)<=end))
  const rows=records.filter(e=>requestMatches(e,filters.q,filters.outcome))
  const a=metrics.archive
  return <Section title="请求记录" description={archive?`${a.backend==='sqlite'?'SQLite 存储':'文件归档'} ${fmt(Math.ceil(a.bytes/1024))} KB，丢弃 ${fmt(a.dropped_writes)} 条`:'归档已关闭，仅显示内存中最近 100 条请求。'} tools={archive && bounds && <Refresh query={query}/>}>
    {a.last_error && <p className="mb-2 text-destructive">归档错误：{a.last_error}</p>}
    <div className="toolbar mb-4"><FilterInput label="搜索 IP、UA、模型、账号、请求 ID"/>
      <Choice label="结果" value={filters.outcome??''} items={{'':'全部结果',...outcomes}} onChange={outcome=>update({outcome})}/><TimeRange defaultRange="0"/>
      {archive&&<Choice label="请求记录条数" value={String(limit)} items={limits} onChange={limit=>update({limit:Number(limit)})}/>}
    </div>
    {bounds && (archive && query.error?<Problem error={query.error} retry={query.refetch}/>:archive && query.isPending?<Loading/>:<>
      <DataTable id="requests" label="请求记录" rows={rows} empty="没有符合筛选条件的请求记录" columns={[
        {title:'时间',value:e=>e.time,cell:e=><span title={dateLabel(e.time)}>{dateLabel(e.time,'time')}</span>},
        {title:'结果',value:e=>e.outcome,cell:e=><Badge variant={e.outcome==='success'?'success':e.outcome==='interrupted'?'warning':'destructive'}>{e.status} {outcomes[e.outcome]??e.outcome}</Badge>},
        {title:'模型',value:e=>e.model}, {title:'账号',value:e=>e.account},
        {title:'耗时',value:e=>e.duration_ms,align:'right',cell:e=>latency(e.duration_ms)},
        {title:'Token',value:tokenCount,align:'right',cell:e=>fmt(tokenCount(e))},
        {title:'积分',value:e=>e.credit_known?e.credit??0:undefined,align:'right',cell:e=>e.credit_known?fmt(e.credit??0):'—'},
        {title:'缓存',align:'right',cell:cacheRate},
        {title:'来源 IP',value:e=>e.client_ip,cell:e=><code>{e.client_ip||'—'}</code>},
        {title:'请求 ID / UA',value:e=>e.request_id,cell:e=><details><summary><code>{e.request_id||'—'}</code></summary>
          <p className="note">{dateLabel(e.time)}<br/>{e.path}<br/>{e.user_agent||'来源未记录'}<br/>首字节 {latency(e.ttfb_ms)}，尝试 {fmt(e.attempts)} 次</p></details>},
      ]}/><p className="note mt-3">命中 {rows.length} / {records.length} 条{records.length>0&&!records.some(e=>e.client_ip||e.user_agent)?'，来源未记录':''}</p>
    </>)}
  </Section>
}

function Stream(){
  const [{channel='all'},update]=useFilters()
  const query=useQuery({queryKey:['logs'],queryFn:({signal})=>get<{entries:LogEntry[]|null}>('logs',signal),refetchInterval:5000})
  const entries=(query.data?.entries??[]).filter(e=>channel==='all'||e.ch===channel)
  const box=useRef<HTMLDivElement>(null)
  const [follow,setFollow]=useState(true)
  useEffect(()=>{if(follow && box.current) box.current.scrollTop=box.current.scrollHeight},[follow,query.data,channel])
  return <Section title="运行日志" description={`最近 ${entries.length} 行，每 5 秒刷新`} tools={<>
    <Segments label="日志频道" value={channel} items={channels} onChange={channel=>update({channel})}/>
    <Button variant="outline" aria-pressed={follow} onClick={()=>setFollow(!follow)}>自动滚动：{follow?'开':'关'}</Button><Refresh query={query}/></>}>
    {query.error?<Problem error={query.error} retry={query.refetch}/>:<div ref={box} role="region" aria-label="日志内容" tabIndex={0} className="log-box" onScroll={e=>{const el=e.currentTarget;if(el.scrollHeight-el.scrollTop-el.clientHeight>24) setFollow(false)}}>
      {entries.length?entries.map((e,i)=><div key={i}><span>{dateLabel(e.ts,'time')}</span><span>{channels[e.ch]??e.ch}</span><span>{e.text}</span></div>):query.isPending?'加载中…':'暂无日志'}
    </div>}
  </Section>
}

function CreditHistory(){
  const [{creditLimit=100},update]=useFilters()
  const query=useQuery({queryKey:['credit_history',creditLimit],queryFn:({signal})=>get<{entries:CreditEntry[]|null}>(`credit_history?limit=${creditLimit}`,signal),refetchInterval:5000})
  const rows=query.data?.entries??[]
  const net=rows.reduce((sum,e)=>sum+(Number(e.delta)||0),0)
  return <Section title="积分历史" description={query.data && `共 ${rows.length} 条，净变动 ${signed(net)} 积分`} tools={<><Choice label="积分历史条数" value={String(creditLimit)} items={limits} onChange={n=>update({creditLimit:Number(n)})}/><Refresh query={query}/></>}>
    {query.error?<Problem title="积分历史不可用" error={query.error} retry={query.refetch}/>:query.isPending?<Loading/>:
      <DataTable id="history" label="积分历史" rows={rows} empty="暂无积分变动记录" columns={[
        {title:'时间',value:e=>e.time,cell:e=>dateLabel(e.time)},
        {title:'账号',value:e=>e.account||e.uid},
        {title:'变动',value:e=>e.delta,align:'right',cell:e=><span className={e.delta>0?'text-success':e.delta<0?'text-destructive':''}>{signed(e.delta)}</span>},
        {title:'变动后余额',value:e=>e.after,align:'right',cell:e=>fmt(e.after??0)},
        {title:'说明',cell:e=>`余额 ${fmt(e.before??0)} → ${fmt(e.after??0)}`},
      ]}/>}
  </Section>
}

export default function Logs(){
  const query=useQuery({...metricsQuery,refetchInterval:5000})
  const m=query.data
  return <>
    {query.error && <Problem error={query.error} retry={query.refetch} title="请求指标不可用"/>}
    {query.isPending?<Loading/>:m && <>
      <Stats items={[
        {label:'已完成请求',value:fmt(m.completed),note:'自本次启动以来'},
        {label:'完成成功率',value:m.completed?`${m.success_rate.toFixed(1)}%`:'—'},
        {label:'HTTP 成功率',value:m.completed?`${m.http_success_rate.toFixed(1)}%`:'—'},
        {label:'平均耗时',value:latency(m.avg_duration_ms)},
        {label:'进行中',value:fmt(m.in_flight)},
      ]}/>
      <Requests metrics={m}/>
    </>}
    <Stream/><CreditHistory/>
  </>
}
