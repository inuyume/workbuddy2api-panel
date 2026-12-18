import { describe, it, expect } from 'vitest'
import {rangeQuery,localInput} from '@/lib/range'
import {matches,percent,cacheRate,duration} from '@/lib/format'
import {detailGroups,expiryRows,expiryTime} from '@/features/packages/expiry'
import {matchesModel,availability,price,type Model} from '@/features/models/catalog'
import type {Filters} from '@/lib/search'
import type {CreditPackage} from '@/lib/types'
import type {ModelLock,RequestEvent} from '@/lib/types'

const f=(patch:Partial<Filters>={}):Filters=>({...patch} as Filters)

describe('时间范围 → 查询参数',()=>{
  it('滚动预设发送 hours；全部历史显式 hours=0，不会被当成近 3 天',()=>{
    expect(rangeQuery(f({range:'72'}),'usage')?.get('hours')).toBe('72')
    expect(rangeQuery(f({range:'0'}),'usage')?.get('hours')).toBe('0')
    expect(rangeQuery(f({range:'0'}),'logs')?.toString()).toBe('')
  })
  it('今天从浏览器本地 00:00 起算',()=>{
    const now=new Date(2026,0,2,15,30)
    const q=rangeQuery(f({range:'today'}),'usage',now)!
    expect(Number(q.get('from'))*1000).toBe(new Date(2026,0,2).getTime())
  })
  it('自定义区间在起止颠倒时返回空（界面标红且不发请求）',()=>{
    expect(rangeQuery(f({range:'custom',from:'2026-01-02T10:00',to:'2026-01-01T10:00'}),'usage')).toBeNull()
    const q=rangeQuery(f({range:'custom',from:'2026-01-01T10:00',to:'2026-01-02T10:00'}),'usage')!
    expect(Number(q.get('from'))).toBeLessThan(Number(q.get('to')))
  })
  it('datetime-local 值不带 Z，避免本地时间被再次偏移',()=>{
    expect(localInput(new Date(2026,0,2,3,4))).toMatch(/^\d{4}-\d{2}-\d{2}T03:04$/)
  })
})

describe('格式化',()=>{
  it('脏数据不渲染 NaN',()=>{
    expect(percent(0,0)).toBe('—')
    expect(cacheRate({})).toBe('—')
    expect(duration(-1)).toBe('—')
  })
  it('多关键词按空格 AND 匹配',()=>{
    expect(matches('glm 5.2 vision','glm vision')).toBe(true)
    expect(matches('glm 5.2 vision','glm text')).toBe(false)
  })
})

describe('积分到期',()=>{
  const p=(name:string,remain:number,end_time:string):CreditPackage=>({name,remain,size:remain,used:0,end_time})
  it('按到期时间排序，已用完的包沉底并折叠',()=>{
    const packs=[p('晚',100,'2026-12-31'),p('用尽',0,'2026-01-01'),p('早',50,'2026-01-10')]
    const g=detailGroups(packs,'end_asc',1)
    expect(g.visible.map(x=>x.name)).toEqual(['早'])
    expect(g.rest.map(x=>x.name)).toEqual(['晚'])
    expect(g.used.map(x=>x.name)).toEqual(['用尽'])
  })
  it('size_desc 排序优先面额',()=>{
    const packs=[p('小',10,'2026-01-10'),p('大',500,'2026-12-31')]
    expect(detailGroups(packs,'size_desc',5).visible.map(x=>x.name)).toEqual(['大','小'])
  })
  it('无时区墙钟按北京时间解析，供精确天数聚合',()=>{
    expect(expiryTime(p('x',1,'2026-01-01 00:00:00'))).toBe(Date.parse('2026-01-01T00:00:00+08:00'))
    expect(expiryTime(p('y',1,''))).toBe(Infinity)
  })
  it('最早到期优先；查询失败与无到期排在最后',()=>{
    const rows=expiryRows([
      {uid:'a',nickname:'甲',remain:10,size:10,error:'boom',packages:[]},
      {uid:'b',nickname:'乙',remain:10,size:10,packages:[p('p',5,'2026-01-20')]},
      {uid:'c',nickname:'丙',remain:10,size:10,packages:[p('p',5,'2026-01-05')]},
    ],new Date('2026-01-01T00:00:00'))
    expect(rows.map(r=>r.uid)).toEqual(['c','b','a'])
    expect(rows[0].daily).toBeGreaterThan(0)
  })
})

describe('模型筛选与可用性',()=>{
  const m:Model={id:'global:glm-5.2',credits:'100',supports_tool_call:true}
  it('限流锁优先于最近请求；无证据标注待验证',()=>{
    const lock:ModelLock={model:'glm-5.2',realm:'global',state:'partial',total:3,locked:1,servable:2}
    expect(availability(m.id,[lock],[])).toBe('部分可用')
    expect(availability(m.id,[],[])).toBe('待验证')
    const ev={model:m.id,status:200,outcome:'success'} as RequestEvent
    expect(availability(m.id,[],[ev])).toBe('可用')
  })
  it('倍率优先使用促销价',()=>{
    expect(price({...m,promo_credits:'0'})).toBe(0)
    expect(price(m)).toBe(100)
  })
  it('能力 / 关键词 / 促销筛选按 AND 生效',()=>{
    const filters=f({q:'glm',realm:'global',cap:'tool',promo:'free'})
    expect(matchesModel({...m,promo_factor:0},filters)).toBe(true)
    expect(matchesModel(m,filters)).toBe(false)
    expect(matchesModel(m,f({cap:'vision'}))).toBe(false)
  })
})
