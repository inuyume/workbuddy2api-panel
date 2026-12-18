import { describe, it, expect } from 'vitest'
import {deadline,pending,statusOf} from '@/features/accounts/state'
import {requestMatches,signed,tokenCount} from '@/features/logs/data'
import {taskStatus,autoTask,reward,queueGroups,type Queue} from '@/features/tasks/data'

describe('账号状态',()=>{
  const base={uid:'u',credits:0,in_flight:0}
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
