import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Confirm, Loading, NoData, Problem, Section, Segments, Stats } from '@/components/common'
import { DataTable } from '@/components/data-table'
import { accountPath, notify, overviewQuery, post } from '@/lib/api'
import { duration, fmt, latency, region } from '@/lib/format'
import type {Account,Overview} from '@/lib/types'
import { nameOf, usePreferences } from '@/stores/preferences'
import { AddAccount } from './add-account'
import { CompensationNotice,Expiry } from './reminders'
import { limitText,statusOf,tokenExpiry } from './state'
import { accountCredit } from '@/features/usage/balance'
import { CreditBar } from '@/features/usage/credit-overview'

type Action='revive'|'disable'|'pause'|'resume'|'checkin'|'balance'|'remove'|'keepalive'
const actions:{action:Action;label:string}[]=[
  {action:'checkin',label:'签到'},{action:'balance',label:'余额'},{action:'keepalive',label:'保活'},
  {action:'revive',label:'解冻'},{action:'resume',label:'恢复选号'},{action:'pause',label:'暂停选号'},
  {action:'disable',label:'禁用'},{action:'remove',label:'移除'},
]
const confirmActions=new Set<Action>(['remove','disable'])

function AccountsTable({accounts,windowSec}:{accounts:Account[];windowSec?:number}){
  const client=useQueryClient(),{remarks}=usePreferences()
  const [filter,setFilter]=useState('all')
  const action=useMutation({mutationFn:({uid,act}:{uid:string;act:Action})=>post(accountPath(uid,act)),
    onSuccess:(result,variables)=>{
      const d=result as {message?:string;credits?:number;file_error?:string;balance_error?:string;checkin_message?:string}
      const warning=d.file_error??d.balance_error
      const label=actions.find(a=>a.action===variables.act)?.label
      notify(warning??d.message??d.checkin_message??(d.credits!=null?`${label}已更新，剩余 ${fmt(d.credits)} 积分`:`${label}已完成`),warning?'warning':'success')
      void client.invalidateQueries({queryKey:['packages'],refetchType:'none'})
    },onSettled:()=>client.invalidateQueries({queryKey:['overview']})})
  const shown=accounts.filter(a=>filter==='all'||statusOf(a).kind===filter)
  return <>
    <div className="toolbar"><Segments label="账号状态" value={filter} items={{all:'全部',healthy:'可用',cooling:'冷却',paused:'已暂停',disabled:'已禁用'}} onChange={setFilter}/><span className="note">{shown.length} / {accounts.length}</span></div>
    <Section title="账号池" description="保活会刷新访问凭证。授权已撤销的账号需要重新登录。">
      <DataTable id="accounts" label="账号池" rows={shown} columns={[
        {title:'账号',value:a=>nameOf(remarks,a.uid,a.nickname),cell:a=><div><b>{nameOf(remarks,a.uid,a.nickname)}</b><div className="note">{a.uid.slice(0,8)}{a.realm&&` · ${region(a.realm)}`}{a.enterprise?' · 企业版':''}</div>
          {a.reason&&<div className="note line-clamp-2">{a.reason}</div>}
          {!!a.rate_limited_models?.length && a.rate_limited_models.map((m,i)=><div key={i} className="note" title={m.reason}>{m.model}：{limitText(m)}</div>)}
        </div>},
        {title:'状态',value:a=>statusOf(a).label,cell:a=>{
          const status=statusOf(a),expiry=tokenExpiry(a.token_expires_at)
          return <div><Badge variant={status.tone}>{status.label}</Badge>
            {expiry&&!a.needs_login && <div title={expiry.title} className={expiry.near?'mt-1 text-xs text-warning':'note'}>{expiry.label}</div>}</div>
        }},
        {title:'积分',value:a=>a.credits,align:'right',cell:a=>{
          const credit=accountCredit(a,windowSec)
          return credit.unlimited?'不限量':<div className="grid min-w-24 gap-1"><b>{fmt(credit.balance)}{(a.credits_total??0)>0&&<span className="note"> / {fmt(a.credits_total)}</span>}</b>
            <CreditBar {...credit} capacity={a.credits_total} small/>
            {credit.soon>0 && <span className="text-xs text-warning">临期 {fmt(credit.soon)}</span>}</div>
        }},
        {title:'成功 / 失败',value:a=>a.success_count??0,align:'right',cell:a=>`${fmt(a.success_count)} / ${fmt(a.err_total)}`},
        {title:'在途',value:a=>a.in_flight,align:'right'},
        {title:'最近一次',value:a=>a.token_usage?.total_tokens??0,align:'right',cell:a=><div className="note">{fmt(a.token_usage?.request_count)} 次 · {fmt(a.token_usage?.total_tokens)} tok<br/>{latency(a.token_usage?.last_latency_ms)} · {a.token_usage?.last_tokens_per_second?.toFixed(1)??'—'} t/s</div>},
        {title:'操作',cell:a=>{
          const available=actions.filter(({action:act})=>{
            if(a.needs_login) return act==='remove'
            if(act==='checkin'&&a.realm==='global') return false
            if(a.enterprise && ['checkin','disable'].includes(act)) return false
            if(act==='revive' && !a.disabled && !a.cooling) return false
            if(act==='resume' && !a.paused) return false
            if(act==='pause' && (a.paused||a.disabled||a.cooling)) return false
            if(act==='disable' && a.disabled) return false
            return true
          })
          return <div className="toolbar justify-end">{a.needs_login&&<AddAccount relogin={a}/>}{available.map(({action:act,label})=>{
            const run=()=>action.mutate({uid:a.uid,act})
            const button=<Button key={act} size="xs" disabled={action.isPending} onClick={confirmActions.has(act)?undefined:run} variant={['revive','resume'].includes(act)?'default':act==='remove'?'destructive':'outline'}>{action.isPending&&action.variables?.uid===a.uid&&action.variables.act===act?'处理中…':label}</Button>
            return confirmActions.has(act)
              ? <Confirm key={act} title={label} description={act==='remove'?'将删除池状态与凭证文件，且不可恢复。':'禁用后不再参与选号，保号任务默认跳过。'} onAccept={run}>{button}</Confirm>
              : button
          })}</div>
        }},
      ]}/>
    </Section>
  </>
}

function Locks({locks}:{locks:NonNullable<Overview['model_locks']>}){
  return <Section title="模型锁池" description="哪些模型不可用、锁定账号数及预计恢复时间。">
    <DataTable id="locks" label="模型锁池" rows={locks} columns={[
      {title:'模型',value:l=>l.model},{title:'域',value:l=>region(l.realm)},
      {title:'状态',value:l=>l.state,cell:l=><Badge variant={l.state==='locked'?'destructive':'warning'}>{l.state==='locked'?'整池不可用':l.state==='starved'?'没号可用':'部分限流'}</Badge>},
      {title:'可选 / 总数',value:l=>l.servable,align:'right',cell:l=>`${fmt(l.servable)} / ${fmt(l.total)}`},
      {title:'锁定账号',value:l=>l.locked,align:'right'},
      {title:'最早解锁',value:l=>l.unlock_at??l.fully_unlock_at,cell:l=><span className="note">{l.unlock_at??l.fully_unlock_at}</span>},
      {title:'原因',value:l=>l.reason,cell:l=><span className="note">{l.reason||'—'}</span>},
    ]}/>
  </Section>
}

export default function Accounts(){
  const client=useQueryClient(),query=useQuery(overviewQuery)
  const bulk=useMutation({mutationFn:(path:string)=>post<{failed?:number}>(path),onSuccess:({failed},path)=>{
    if(path==='balance_all') notify(failed?`${failed} 个账号刷新失败，已保留上次余额`:'余额已刷新',failed?'warning':'success')
    else notify('任务已触发，结果见运行日志','info')
    void client.invalidateQueries({queryKey:['overview']})
  }})
  const data=query.data
  return <>
    <div className="page-head"><div className="toolbar">
      {(['checkin_all','travel_all','activity_all','keepalive_all','balance_all'] as const).map(path=><Button key={path} size="sm" variant="outline" disabled={bulk.isPending} onClick={()=>bulk.mutate(path)}>
        {path==='checkin_all'?'全部签到':path==='travel_all'?'旅行巡检':path==='activity_all'?'活跃上报':path==='keepalive_all'?'全部保活':'刷新余额'}</Button>)}
      <AddAccount/>
    </div></div>
    {query.error?<Problem error={query.error} retry={query.refetch}/>:query.isPending||!data?<Loading/>:<>
      <Stats items={[
        {label:'账号总数',value:fmt(data.total),key:'total'},{label:'可用',value:fmt(data.healthy),key:'healthy'},
        {label:'冷却中',value:fmt(data.cooling),key:'cooling'},{label:'已禁用',value:fmt(data.disabled),key:'disabled'},
        {label:'已暂停选号',value:fmt(data.paused),key:'paused'},{label:'粘性会话',value:fmt(data.sticky_sessions),key:'sticky'},
      ]}/>
      <CompensationNotice/><Expiry overview={data}/>
      {data.accounts?.length?<AccountsTable accounts={data.accounts} windowSec={data.expiring_soon_sec}/>:<NoData title="账号池是空的">点击右上角「添加账号」登录一个 WorkBuddy 账号。</NoData>}
      {!!data.model_locks?.length&&<Locks locks={data.model_locks}/>}
      <p className="note">{data.redis_mode==='upstash'?'SQLite + Redis 镜像':'SQLite 本地存储'} · 运行 {duration(data.uptime_sec)} · {data.auth_required?'密钥鉴权已开启':'未启用鉴权'}</p>
    </>}
  </>
}
