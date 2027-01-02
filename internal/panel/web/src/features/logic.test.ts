import { describe, it, expect } from 'vitest'
import {deadline,pending,statusOf,tokenExpiry} from '@/features/accounts/state'
import {changes,defaults,schema} from './settings/schema'
import {historyParams,requestMatches,signed,tokenCount} from '@/features/logs/data'
import {taskStatus,autoTask,reward,queueGroups,type Queue} from '@/features/tasks/data'
import {creditSummary} from './usage/balance'

describe('首页账户积分',()=>{
  const now=Date.parse('2027-01-01T00:00:00+08:00')
  const a={uid:'a',credits:100,in_flight:0}
  it('临期是余额的子集，不重复累计，排除企业无限额度哨兵',()=>{
    const data=creditSummary([a,{...a,uid:'b',credits_expiring:120},{...a,uid:'c',credits_total:-1,credits:999999}])
    expect([data.balance,data.soon,data.unlimited]).toEqual([200,100,1])
    expect(data.rows[0].account.uid).toBe('b')
  })
  it('旧快照按窗口汇总未过期批次，空账号和零余额均可显示',()=>{
    const batches=[-1,1,2,9].map(d=>({date:'',expires_at:new Date(now+d*86400000).toISOString(),remain:25}))
    expect(creditSummary([{...a,credits_expiry_buckets:batches}],172800,now).soon).toBe(50)
    expect(creditSummary([]).balance).toBe(0)
    expect(creditSummary([{...a,credits:0,credits_expiring:7}]).soon).toBe(0)
  })
  it('过期和旧窗口的汇总不覆盖有效批次，边界日取服务端逐包金额',()=>{
    const first={date:'2027-01-02',expires_at:'2027-01-02T00:00:00+08:00',remain:35}
    const account={...a,credits_expiring:10,credits_expiry_buckets:[first]}
    expect(creditSummary([account],86400,now).soon).toBe(10)
    expect(creditSummary([account],7200,now).soon).toBe(0)
    expect(creditSummary([account],86400,now+86400000).soon).toBe(0)
    expect(creditSummary([account],0,now).soon).toBe(35)
  })
})

describe('模型路由',()=>{
  const initial=defaults({models:{aliases:{'claude-*':'cn:test'},hidden:['cn:hidden']}})
  it('按完整映射替换，清空所有规则后仍提交空字典',()=>{
    expect(changes({...initial,models__aliases:''},initial).body).toEqual({models:{aliases:{}}})
    expect(changes({...initial,models__aliases:'one = alpha\ntwo* = global:beta'},initial).body).toEqual({models:{aliases:{one:'alpha','two*':'global:beta'}}})
  })
  it('拒绝重复和非末尾星号',()=>{
    for(const rule of ['x = one\nx = two','a*b = x','cn:a = x','x = global:']) expect(schema.safeParse({...initial,models__aliases:rule}).success).toBe(false)
  })
})

describe('账号状态',()=>{
  const base={uid:'u',credits:0,in_flight:0}
  it('区别凭证即将过期和明确需要重新登录',()=>{
    expect(tokenExpiry(100,0)?.near).toBe(true)
    expect(tokenExpiry(0)).toBeNull()
    expect(statusOf({...base,disabled:true,needs_login:true}).label).toBe('需重新登录')
  })
  it('禁用与暂停分别标注，且暂停不视为冷却',()=>{
    expect(statusOf({...base,disabled:true}).kind).toBe('disabled')
    expect(statusOf({...base,paused:true}).kind).toBe('paused')
    expect(statusOf(base).kind).toBe('healthy')
  })
  it('熔断、连败、积分冷却分别显示',()=>{
    const future=new Date(Date.now()+60000).toISOString()
    expect(statusOf({...base,breaker_until:future}).label).toContain('熔断')
    expect(statusOf({...base,degrade_until:future}).label).toContain('连败降权')
    expect(statusOf({...base,cool_remaining_sec:60,cool_kind:'hard_credit'}).label).toContain('积分冷却')
  })
})

describe('官方补偿',()=>{
  const row={uid:'a',status:{active:true,claimed:false,credit_num:500}}
  it('只有生效、未领、积分大于零且未跳过的账号可领',()=>{
    expect(pending(row)).toBe(true)
    expect(pending({...row,status:{...row.status,claimed:true}})).toBe(false)
    expect(pending({...row,skip:'enterprise'})).toBe(false)
    expect(pending({...row,error:'boom'})).toBe(false)
  })
  it('查询失败必须显形，截止 48 小时内标紧急',()=>{
    const soon=deadline(new Date(Date.now()+3600000).toISOString().replace('T',' ').slice(0,19))
    const later=deadline(new Date(Date.now()+10*86400000).toISOString().replace('T',' ').slice(0,19))
    expect(soon.urgent).toBe(true)
    expect(later.urgent).toBe(false)
    expect(deadline().label).toBe('无截止信息')
  })
})

describe('请求日志',()=>{
  const e={time:'',request_id:'r',path:'',status:200,outcome:'success',duration_ms:0,credit_known:false,model:'glm',client_ip:'1.2.3.4'}
  it('搜索对多个字段做 AND 匹配，结果精确筛选',()=>{
    expect(requestMatches(e,'glm 1.2','success')).toBe(true)
    expect(requestMatches(e,'glm 5','success')).toBe(false)
    expect(requestMatches(e,'','http_error')).toBe(false)
    expect(requestMatches({...e,failure_kind:'upstream_auth',failure_reason:'上游拒绝鉴权'},'auth 鉴权')).toBe(true)
  })
  it('任务与请求共享时间区间，导出不受预览条数或另一页条件影响',()=>{
    const filters={range:'custom' as const,from:'2026-12-01T00:00',to:'2026-12-02T00:00',limit:100,q:'glm 失败',outcome:'stream_error',taskAccount:'甲 & 乙',taskType:'checkin',taskStatus:'failed'}
    const tasks=historyParams('tasks',filters)!,requests=historyParams('requests',filters)!
    const times={from:String(Date.parse(filters.from)/1000),to:String(Date.parse(filters.to)/1000)}
    expect(Object.fromEntries(tasks)).toEqual({...times,account:filters.taskAccount,task_type:'checkin',status:'failed'})
    expect(Object.fromEntries(requests)).toEqual({...times,q:'glm 失败',outcome:'stream_error'})
    expect(historyParams('tasks',{...filters,to:'2026-01-01T00:00'})).toBeNull()
  })
  it('未观测积分不伪造数值；失败不渲染 NaN',()=>{
    expect(signed(NaN)).toBe('—')
    expect(signed(5)).toBe('+5')
    expect(signed(-5)).toBe('−5')
    expect(tokenCount(e)).toBe(0)
  })
})

describe('任务',()=>{
  it('进度排序先于已领取沉底；可自动任务覆盖 17 项及小程序口径',()=>{
    expect(taskStatus({claimed:true,claimable:false,locked:false,current:0,target:0,task_code:'x',uid:'u'})).toBe('已领取')
    expect(autoTask('first_buddy')).toBe(true)
    expect(autoTask('Expert_Philanthropy')).toBe(false)
    expect(autoTask('school_season')).toBe(true)
  })
  it('奖励文案覆盖积分、能量和 Buddy',()=>{
    expect(reward({credit:100,energy:5,reward_buddy:true,uid:'',current:0,target:0,claimed:false,claimable:false,locked:false,task_code:'x'})).toBe('+100 分 · +5 能 · Buddy')
  })
  it('队列按账号分组，结束后残留项不覆盖扫描结果由前端 seq 判断',()=>{
    const q:Queue={started:true,running:false,total:2,conc:1,seq:3,items:[
      {uid:'a',nickname:'甲',kind:'growth',code:'x',status:'done'},
      {uid:'a',nickname:'甲',kind:'growth',code:'y',status:'error'},
    ]}
    expect(queueGroups(q).length).toBe(1)
    expect(queueGroups(q)[0].length).toBe(2)
  })
})
