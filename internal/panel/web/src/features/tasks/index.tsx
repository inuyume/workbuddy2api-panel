import { useMemo, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Check, CircleDashed, CircleDot, LoaderCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Choice, Confirm, Loading, NoData, Problem, Refresh, Section, Stats } from '@/components/common'
import { DataTable } from '@/components/data-table'
import { copyText, get, notify, overviewQuery, post, refreshAccounts } from '@/lib/api'
import { fmt } from '@/lib/format'
import { useFilters } from '@/lib/search'
import { nameOf, usePreferences } from '@/stores/preferences'
import TaskList from './task-list'
import {queueGroups,type Queue,type TaskAccount,type VoucherAccount} from './data'

export default function Tasks(){
  const [filters,update]=useFilters(),{remarks}=usePreferences()
  const [scan,setScan]=useState<TaskAccount[]|null>(null)
  const overview=useQuery(overviewQuery)
  const scanning=useMutation({mutationFn:()=>post<{accounts:TaskAccount[];pending_count:number}>('tasks/scan_all'),
    onSuccess:d=>{setScan(d.accounts);notify(`扫描完成，待办 ${d.pending_count} 项`)},onError:e=>notify(e.message,'error')})
  const run=useMutation({mutationFn:()=>post<{started:boolean;message?:string}>('tasks/run_queue',{concurrency:Number(filters.status||1)}),
    onSuccess:d=>{notify(d.message??'队列已启动',d.started?'info':'warning');refreshAccounts()},onError:e=>notify(e.message,'error')})
  const queue=useQuery({queryKey:['task-queue'],queryFn:({signal})=>get<Queue>('tasks/queue',signal),refetchInterval:q=>q.state.data?.running?3000:false})
  const q=queue.data
  const groups=useMemo(()=>q?queueGroups(q):[],[q])
  const done=q?.items?.filter(i=>i.status==='done').length??0
  const showVouchers=filters.channel==='vouchers'
  return <>
    <div className="page-head"><div className="toolbar">
      <Button size="sm" variant="outline" disabled={scanning.isPending||!overview.data?.total} onClick={()=>scanning.mutate()}>{scanning.isPending?'扫描中…':'扫描全部待办'}</Button>
      <Confirm title="执行全部待办" description="将扫描所有账号并把未完成的任务排队执行。含真实对话的任务可能需要数分钟，确认继续？" onAccept={()=>run.mutate()}>
        <Button size="sm" onClick={event=>event.preventDefault()} disabled={run.isPending||q?.running}>{run.isPending?'启动中…':'执行全部待办'}</Button>
      </Confirm>
      <Choice label="账号并发" value={filters.status??'1'} items={{'1':'并发 1','2':'并发 2','3':'并发 3'}} onChange={status=>update({status})}/>
      <Button size="sm" variant="outline" onClick={()=>update({channel:showVouchers?undefined:'vouchers'})}>{showVouchers?'返回任务':'查询券码'}</Button>
    </div></div>
    <Stats items={[
      {label:'队列进度',value:`${done} / ${q?.total??0}`,key:'done'},
      {label:'执行状态',value:q?.running?'执行中':q?.started?'已结束':'未启动',key:'state'},
      {label:'账号并发',value:fmt(q?.conc),key:'conc'},
      {label:'已扫描待办',value:fmt(scan?.reduce((n,a)=>n+(a.growth?.length??0),0)??0),key:'pending'},
    ]}/>
    {showVouchers?<Vouchers/>:!scan?<NoData title="还没有扫描过">扫描所有账号的成长任务，把未完成的任务排成一列。</NoData>:<>
      {!!scan.length && <TaskList accounts={scan} onChanged={()=>scanning.mutate()}/>}
      {!!q?.items?.length && <Section title="执行队列" description="仅在队列运行时自动刷新。" tools={<Refresh query={queue}/>}>
        <ul className="grid gap-2">{groups.map((items,i)=><li key={i} className="rounded-lg border p-3"><b>{nameOf(remarks,items[0].uid,items[0].nickname)}</b>
          <ul className="note mt-1">{items.map((item,j)=><li key={j} className="toolbar">
            {item.status==='done'?<Check className="size-3 text-success"/>:item.status==='running'?<LoaderCircle className="size-3 animate-spin"/>:item.status==='error'?<CircleDot className="size-3 text-destructive"/>:<CircleDashed className="size-3"/>}
            <code>{item.code}</code><span className="ml-auto wrap-anywhere">{item.message||item.status}</span>
          </li>)}</ul>
        </li>)}</ul>
      </Section>}
    </>}
    <p className="note">队列由后端维护，切换页面或刷新不会中断执行；同一账号同时只允许一个任务动作。</p>
  </>
}

function Vouchers(){
  const query=useQuery({queryKey:['school-vouchers'],queryFn:()=>get<{accounts:VoucherAccount[]|null}>('school/vouchers'),staleTime:600000})
  const data=query.data?.accounts??[]
  const rows=data.flatMap(a=>(a.vouchers??[]).map(v=>({...v,uid:a.uid,nickname:a.nickname})))
  return <Section title="开学季券码" description="过去活动中抽中的第三方券，活动现已结束。" tools={<Refresh query={query}/>}>
    {query.error?<Problem error={query.error} retry={query.refetch}/>:query.isPending?<Loading/>:<>
      <DataTable id="vouchers" label="券码" rows={rows} empty="没有抽到券" columns={[
        {title:'奖品',value:v=>v.prize_name||v.sku_code||'券'},
        {title:'账号',value:v=>v.nickname||v.uid},
        {title:'券码',value:v=>v.code,cell:v=><div className="toolbar"><code>{v.code||'—'}</code>{v.code&&<Button size="xs" variant="ghost" onClick={()=>copyText(v.code!)}>复制</Button>}</div>},
        {title:'有效期',value:v=>v.valid_to,cell:v=>v.valid_to&&Date.parse(v.valid_to)<Date.now()?'已过期':v.valid_to||'长期有效'},
      ]}/>
      {data.filter(a=>a.error).map(a=><p key={a.uid} className="note text-destructive">{a.nickname||a.uid}：{a.error}</p>)}
    </>}
  </Section>
}
