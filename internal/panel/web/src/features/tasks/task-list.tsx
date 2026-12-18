import { useState } from 'react'
import { useQuery, useMutation } from '@tanstack/react-query'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Section } from '@/components/common'
import { DataTable } from '@/components/data-table'
import { accountPath, notify, post } from '@/lib/api'
import { nameOf, usePreferences } from '@/stores/preferences'
import {autoTask,reward,taskStatus,type TaskAccount,type Task} from './data'

export default function TaskList({accounts,onChanged}:{accounts:TaskAccount[];onChanged:()=>void}) {
  const {remarks}=usePreferences()
  const [uid,setUid]=useState(accounts[0]?.uid??'')
  const query=useQuery({queryKey:['tasks',uid],queryFn:()=>post<{tasks:Task[]|null}>(accountPath(uid,'tasks')),staleTime:0,refetchOnReconnect:false})
  const action=useMutation({mutationFn:(code:string)=>{
    const act=query.data?.tasks?.find(t=>t.task_code===code)?.claimable?'claim':'auto'
    return post(accountPath(uid,`tasks/${act}`),{task_code:code})
  },onSuccess:r=>{
    const d=r as {claimed?:boolean;credit?:number;message?:string}
    notify(d.message??(d.claimed?`已领取 +${d.credit} 积分`:'任务已执行'))
    onChanged();void query.refetch()
  },onError:e=>notify(e.message,'error')})
  const all=useMutation({mutationFn:(path:string)=>post(accountPath(uid,path)),onSuccess:r=>{
    const d=r as {accepted?:number;message?:string;results?:{status:string}[]}
    notify(d.message??`已接受 ${d.accepted??''} 项，完成 ${d.results?.filter(x=>x.status==='done').length??0} 项`)
    onChanged();void query.refetch()
  },onError:e=>notify(e.message,'error')})
  const tasks=(query.data?.tasks??[]).slice().sort((a,b)=>Number(a.claimed)-Number(b.claimed)||Number(b.claimable)-Number(a.claimable))
  return <Section title="成长任务" description="进度由网关读取；一键完成通过行为事件上报，纯 API 无需客户端。" tools={
    <div className="toolbar"><select aria-label="选择账号" value={uid} onChange={e=>setUid(e.target.value)} className="h-8 rounded-lg border bg-transparent px-2 text-sm">
      {accounts.map(a=><option key={a.uid} value={a.uid}>{nameOf(remarks,a.uid,a.nickname)}</option>)}
    </select><Button size="sm" variant="outline" disabled={all.isPending} onClick={()=>all.mutate('tasks/accept_all')}>全部接受</Button>
      <Button size="sm" disabled={all.isPending} onClick={()=>all.mutate('tasks/auto_all')}>一键完成全部</Button></div>
  }>
    {query.error?<p className="text-destructive">{query.error.message}</p>:query.isPending?<p className="note">正在读取任务…</p>:
      <DataTable id="tasklist" label="成长任务" rows={tasks} empty="该账号暂无任务" columns={[
        {title:'任务',value:t=>t.title??t.task_code,cell:t=><div><b>{t.title||t.task_code}</b><div className="note">{t.task_code}{t.tag&&` · ${t.tag}`}<br/>{t.task_desc||t.description}</div></div>},
        {title:'进度',value:t=>t.current,align:'right',cell:t=>t.target?`${t.current} / ${t.target}`:'—'},
        {title:'奖励',align:'right',value:t=>t.credit??0,cell:reward},
        {title:'状态',value:taskStatus,cell:t=><Badge variant={t.claimed?'success':t.claimable?'warning':'secondary'}>{taskStatus(t)}</Badge>},
        {title:'操作',cell:t=><div className="toolbar justify-end">{t.claimable && <Button size="xs" disabled={action.isPending} onClick={()=>action.mutate(t.task_code)}>领取</Button>}
          {!t.claimed&&!t.locked&&t.claimable&&<Button size="xs" variant="outline" disabled={action.isPending} onClick={()=>action.mutate(t.task_code)}>接受</Button>}
          {!t.claimed&&!t.locked&&autoTask(t.task_code)&&<Button size="xs" variant="outline" disabled={action.isPending} onClick={()=>action.mutate(t.task_code)}>一键完成</Button>}
          {t.jump_url&&<Badge variant="outline" title={t.jump_url}>需客户端</Badge>}</div>},
      ]}/>}
  </Section>
}
