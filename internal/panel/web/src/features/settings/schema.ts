import {z} from 'zod'

export type Values=Record<string,string|boolean>
export interface Spec {
  path:string
  label:string
  kind?:'switch'|'duration'|'hours'|'list'|'integer'|'decimal'|'secret'|'choice'|'textarea'|'aliases'
  min?:number
  hint?:string
  restart?:boolean
  options?:Record<string,string>
}
const strategies={weighted_random:'加权随机',round_robin:'轮询',sequential_exhaust:'顺序耗尽'}
const hours=(name:string,label:string):Spec[]=>[
  {path:`schedule.${name}_enabled`,label,kind:'switch'},
  {path:`schedule.${name}_hours`,label:`${label}时点`,kind:'hours',hint:'0–23 点，多个时点用逗号分隔'},
]
export const groups:{title:string;fields:Spec[]}[]=[
  {title:'服务与面板',fields:[
    {path:'listen',label:'监听地址',restart:true},
    {path:'api_key',label:'更换 API 密钥',kind:'secret',hint:'保存后面板同步使用新密钥。留空保留原值。'},
    {path:'panel.package_detail_limit',label:'每个账号默认显示的积分包数',kind:'integer'},
  ]},
  {title:'对话入口保护',fields:[
    {path:'inbound_chat_limit.per_min',label:'每分钟请求数',kind:'integer',min:0,hint:'三种对话协议共用，0 关闭速率限制'},
    {path:'inbound_chat_limit.burst',label:'允许突发请求数',kind:'integer',min:0,hint:'0 使用每分钟请求数'},
    {path:'inbound_chat_limit.max_concurrent',label:'网关在途对话上限',kind:'integer',min:0,hint:'流式请求占用到结束或断开，0 不限'},
    {path:'server.max_payload_bytes',label:'对话请求体上限（字节）',kind:'integer',min:0,hint:'0 使用默认 64 MiB（67108864 字节）'},
  ]},
  {title:'日志与隐私',fields:[
    {path:'logging.request_client_info',label:'记录调用来源（IP 和 User-Agent）',kind:'switch'},
    {path:'upstream.passthrough_ip',label:'向上游转发客户端 IP',kind:'switch',restart:true},
    {path:'logging.request_archive_enabled',label:'将请求记录写入 SQLite',kind:'switch',restart:true},
    {path:'logging.request_retention_days',label:'请求记录保留天数',kind:'integer',restart:true},
    {path:'logging.request_archive_max_mb',label:'请求记录容量上限（MiB）',kind:'integer',restart:true},
  ]},
  {title:'定时任务',fields:[
    ...hours('checkin','自动签到'), ...hours('travel','猫猫旅行'), ...hours('activity','活跃上报'),
    ...hours('keepalive','Token 保活'), ...hours('growth','成长任务'), ...hours('blackcat','夜猫子任务'),
    {path:'schedule.balance_refresh_enabled',label:'后台刷新余额',kind:'switch'},
    {path:'schedule.balance_refresh_minutes',label:'余额刷新间隔（分钟）',kind:'integer'},
    {path:'schedule.task_sweep_enabled',label:'任务补领清扫',kind:'switch'},
    {path:'schedule.task_sweep_minutes',label:'清扫间隔（分钟）',kind:'integer'},
    {path:'schedule.include_disabled_in_tasks',label:'保号任务覆盖已禁用账号（已撤销授权的除外）',kind:'switch'},
  ]},
  {title:'账号池调度',fields:[
    {path:'pool.strategy.domestic',label:'国内版调度策略',kind:'choice',options:strategies},
    {path:'pool.strategy.international',label:'国际版调度策略',kind:'choice',options:strategies},
    {path:'pool.account_order.domestic',label:'国内版账号顺序',kind:'list',hint:'UID 用逗号分隔，留空恢复默认顺序'},
    {path:'pool.account_order.international',label:'国际版账号顺序',kind:'list',hint:'UID 用逗号分隔，留空恢复默认顺序'},
    {path:'pool.max_in_flight',label:'单账号最大在途请求',kind:'integer',min:0},
    {path:'pool.max_in_flight_global',label:'国际版在途上限',kind:'integer'},
    {path:'pool.idle_weight_per_hour',label:'每小时闲置补偿',kind:'decimal'},
    {path:'pool.idle_weight_max',label:'闲置补偿上限',kind:'decimal'},
    {path:'pool.cost_explore_interval',label:'成本探索窗口',kind:'duration'},
    {path:'pool.credit_floor',label:'积分保底',kind:'integer',min:0},
    {path:'pool.prefer_expiring',label:'快过期积分优先',kind:'switch'},
    {path:'pool.expiring_soon',label:'快过期路由窗口',kind:'duration'},
  ]},
  {title:'冷却与熔断',fields:[
    {path:'cooldown.soft_rate',label:'软限流冷却基数',kind:'duration'},
    {path:'cooldown.soft_rate_max',label:'软冷却退避上限',kind:'duration'},
    {path:'pool.breaker_threshold',label:'连续失败熔断阈值',kind:'integer'},
    {path:'pool.breaker_cooldown',label:'熔断基础时长',kind:'duration'},
    {path:'pool.breaker_cooldown_max',label:'熔断退避上限',kind:'duration'},
    {path:'pool.degrade_threshold',label:'连败降权阈值',kind:'integer'},
    {path:'pool.degrade_cooldown',label:'连败降权时长',kind:'duration'},
    {path:'pool.degrade_cooldown_max',label:'连败降权上限',kind:'duration'},
  ]},
  {title:'模型路由',fields:[
    {path:'models.aliases',label:'模型别名',kind:'aliases',hint:'每行一条，格式为「别名 = 目标模型」。精确匹配优先，其次选最长的 * 前缀。带 cn: 或 global: 的请求直接使用指定模型。清空后取消所有映射。'},
    {path:'models.hidden',label:'隐藏模型',kind:'list',hint:'按模型 ID 填写，多个用逗号分隔。隐藏后也会拒绝调用。'},
    {path:'global.enabled',label:'启用国际版路由',kind:'switch'},
    {path:'pool.cross_domain_fallback',label:'未指定地区时允许跨域回退',kind:'switch'},
  ]},
  {title:'会话与上游',fields:[
    {path:'session_sticky.enabled',label:'会话粘性路由',kind:'switch',restart:true},
    {path:'session_sticky.ttl',label:'会话粘性 TTL',kind:'duration',restart:true},
    {path:'upstream.timeout_seconds',label:'短请求超时（秒）',kind:'integer',restart:true},
    {path:'upstream.header_timeout_seconds',label:'首字节超时（秒）',kind:'integer',restart:true},
    {path:'upstream.idle_timeout_seconds',label:'流空闲超时（秒）',kind:'integer',restart:true},
    {path:'upstream.user_agent',label:'出站 User-Agent',restart:true,hint:'留空使用内置默认值'},
    {path:'prompt.mode',label:'系统提示词模式',kind:'choice',options:{custom:'替换',append:'追加',passthrough:'透传'},hint:'保存后立即生效：passthrough 透传原始 system；append 追加网关提示词；custom 用下方正文替换'},
    {path:'prompt.file',label:'提示词文件路径',hint:'留空使用内置默认提示词；仅在下方「提示词正文」留空时读取'},
    {path:'prompt.text',label:'提示词正文（内联优先）',kind:'textarea',hint:'非空时直接作为网关提示词正文并热生效；留空恢复为读取提示词文件 / 内置默认。'},
    {path:'features.sanitize_blacklist_fingerprints',label:'出站请求指纹脱敏',kind:'switch'},
  ]},
]
const fields=groups.flatMap(g=>g.fields)
export const keyOf=(field:Spec)=>field.path.replaceAll('.','__')
const split=(s:string)=>s.split(/[,，\s]+/).filter(Boolean)
const duration=/^(?:0|(?:(?:\d+(?:\.\d*)?|\.\d+)(?:ns|us|µs|μs|ms|s|m|h))+)$/

function aliasEntries(raw:string) {
  return raw.split(/\r?\n/).filter(line=>line.trim()).map(line=>line.split('=').map(s=>s.trim()))
}

export const schema=z.record(z.string(),z.union([z.boolean(),z.string()])).superRefine((values,ctx)=>{
  for(const field of fields){
    const key=keyOf(field),value=values[key]
    if(typeof value!=='string'||!value.trim()) continue
    const raw=value.trim()
    const invalid=(message:string)=>ctx.addIssue({code:'custom',message,path:[key]})
    if(field.kind==='aliases'){
      const seen=new Set<string>()
      for(const pair of aliasEntries(raw)){
        const [name,target]=pair
        if(pair.length!==2||!name||!target||/[\s:*]/.test(name.replace(/\*$/,''))||/[\s*]|:$/.test(target)) return invalid('请按「别名 = 目标模型」填写，* 只能在别名末尾。')
        if(seen.has(name)) return invalid(`别名 ${name} 重复，请只保留一条。`)
        seen.add(name)
      }
    }
    if(field.kind==='duration' && !duration.test(raw)) invalid('请输入时长，例如 30m、600s、1h30m。')
    if(field.kind==='hours' && (!split(raw).length || split(raw).some(h=>!/^\d+$/.test(h)||Number(h)>23))) invalid('时点必须是 0 至 23 的整数。')
    if(field.kind==='integer' && (!Number.isSafeInteger(Number(raw))||Number(raw)<(field.min??1))) invalid(`请输入不小于 ${field.min??1} 的整数。`)
    if(field.kind==='decimal' && (!Number.isFinite(Number(raw))||Number(raw)<0)) invalid('请输入非负数。')
  }
})

export function defaults(config:Record<string,unknown>):Values {
  return Object.fromEntries(fields.map(f=>{
    const value=f.path.split('.').reduce<unknown>((obj,k)=>(obj as Record<string,unknown>)?.[k],config)
    if(f.kind==='aliases') return [keyOf(f),Object.entries(value??{}).map(([k,v])=>`${k} = ${v}`).join('\n')]
    return [keyOf(f),f.kind==='switch'?Boolean(value):Array.isArray(value)?value.join(', '):String(value??Object.keys(f.options??{})[0]??'')]
  }))
}

// Send only edits; server-side deep merge preserves unexposed settings and unknown keys.
export function changes(values:Values,initial:Values) {
  const body:Record<string,unknown>={}
  const changed:Spec[]=[]
  for(const field of fields){
    const key=keyOf(field),raw=values[key]
    if(raw===undefined || initial[key]===raw) continue
    let value:unknown=raw
    if(typeof raw==='string'){
      const s=raw.trim()
      if(!s && field.kind!=='list' && field.kind!=='textarea' && field.kind!=='aliases' && !['upstream.user_agent','prompt.file'].includes(field.path)) continue
      if(field.kind==='aliases') value=Object.fromEntries(aliasEntries(raw))
      else if(field.kind==='list') value=split(s)
      else if(field.kind==='hours') value=split(s).map(Number)
      else if(field.kind==='integer'||field.kind==='decimal') value=Number(s)
      else value=field.kind==='textarea'?raw:s
    }
    const path=field.path.split('.')
    const leaf=path.pop()!
    const parent=path.reduce<Record<string,unknown>>((o,k)=>(o[k]??={}) as Record<string,unknown>,body)
    parent[leaf]=value
    changed.push(field)
  }
  return {body,changed}
}
