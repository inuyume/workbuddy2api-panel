import { useQuery } from '@tanstack/react-query'
import { Copy } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Choice, FilterInput, Loading, Problem, Refresh, Section, Segments } from '@/components/common'
import { DataTable } from '@/components/data-table'
import { copyText, get, metricsQuery, overviewQuery } from '@/lib/api'
import { fmt } from '@/lib/format'
import { useFilters } from '@/lib/search'
import {availability,matchesModel,price,type Model,type Probe} from './catalog'

function Output({model,probe}:{model:Model;probe?:Probe}) {
  if(!probe) return fmt(model.max_output_tokens)
  const measured=probe.measured
  return <div title={probe.note}>{fmt(model.max_output_tokens)}<div className="note">{measured?`实测 ${probe.verdict==='at_least'?'≥':''}${fmt(measured)}`:'未测出'}</div>
    {probe.tested_at && <div className="note">{probe.tested_at.slice(0,10)}</div>}</div>
}

function ModelName({model:m}:{model:Model}) {
  return <div><div className="flex items-center gap-1"><b className="wrap-anywhere" translate="no">{m.id}</b><Button variant="ghost" size="icon-xs" aria-label={`复制 ${m.id}`} onClick={()=>copyText(m.id)}><Copy aria-hidden/></Button></div><span className="note" title={m.description}>{[m.name,m.vendor].filter(Boolean).join(' / ')}</span></div>
}

const capabilities:Record<string,string>={'text-to-image':'文生图','image-to-image':'图生图','text-to-video':'文生视频','image-to-video':'图生视频'}
type GenerationModel=Model & {kind:'image'|'video'}

function GenerationCatalog({kind}:{kind:'image'|'video'}) {
  const [filters,update]=useFilters()
  const catalog=useQuery({queryKey:['generation-models'],queryFn:({signal})=>get<{data:GenerationModel[]}>('/v1/generation/models',signal),staleTime:600000})
  const rows=(catalog.data?.data??[]).filter(m=>m.kind===kind && matchesModel(m,{realm:filters.realm,q:filters.q}))
  return <>
    <div className="toolbar">
      <FilterInput label="搜索模型、厂商、标签"/>
      <Choice label="域" value={filters.realm??''} items={{'':'全部域',cn:'国内版',global:'国际版'}} onChange={realm=>update({realm})}/>
      <Refresh query={catalog}>刷新目录</Refresh>
    </div>
    {catalog.error?<Problem error={catalog.error} retry={catalog.refetch} title="生成模型读取失败"/>:catalog.isPending?<Loading/>:
      <Section title={kind==='image'?'图片生成与编辑':'视频生成'} tools={<span className="note">{rows.length} 个模型</span>}
        description={kind==='image'?'生成用 /v1/images/generations，编辑用 /v1/images/edits。':'提交至 /v1/videos，用返回的 ID 查询生成进度。'}>
        <DataTable id="generation" label="生成模型目录" rows={rows} empty="没有符合条件的生成模型" columns={[
          {title:'模型',value:m=>m.id,cell:m=><ModelName model={m}/>},
          {title:'能力',cell:m=><div className="toolbar">{m.tags?.filter(tag=>Object.hasOwn(capabilities,tag)).map(tag=><Badge key={tag} variant="outline">{capabilities[tag]}</Badge>)}</div>},
          {title:'计费',value:price,align:'right',cell:m=>m.credits||'—'},
        ]}/>
      </Section>}
  </>
}

export default function Models(){
  const [{tab},update]=useFilters()
  const kind=tab==='image'||tab==='video'?tab:'chat'
  return <>
    <Segments label="模型类型" items={{chat:'对话',image:'图片',video:'视频'}} value={kind} onChange={tab=>update({tab,q:undefined,sort:undefined})}/>
    {kind==='chat'?<ChatCatalog/>:<GenerationCatalog kind={kind}/>}
  </>
}

function ChatCatalog(){
  const [filters,update]=useFilters()
  const overview=useQuery(overviewQuery)
  const catalog=useQuery({queryKey:['models'],queryFn:()=>get<{models:Model[]|null}>('models'),staleTime:600000})
  const probes=useQuery({queryKey:['model_probes'],queryFn:({signal})=>get<{probes:Record<string,Probe>}>('model_probes',signal)})
  const metrics=useQuery(metricsQuery)
  const all=catalog.data?.models??[]
  const rows=all.filter(m=>matchesModel(m,filters))
  const efforts=[...new Set(all.flatMap(m=>m.supported_efforts??[]))]
  const reload=()=>Promise.all([catalog.refetch(),probes.refetch(),overview.refetch(),metrics.refetch()])
  const measured=probes.data?.probes??{}
  return <>
    <div className="toolbar">
      <FilterInput label="搜索模型、厂商、标签"/>
      <Choice label="域" value={filters.realm??''} items={{'':'全部域',cn:'国内版',global:'国际版'}} onChange={realm=>update({realm})}/>
      <Choice label="能力" value={filters.cap??''} items={{'':'全部能力',tool:'工具调用',vision:'视觉',reasoning:'推理',default:'默认模型'}} onChange={cap=>update({cap})}/>
      <Choice label="思考档" value={filters.effort??''} items={{'':'全部档位',...Object.fromEntries(efforts.map(e=>[e,e])),off:'可关闭'}} onChange={effort=>update({effort})}/>
      <Choice label="促销" value={filters.promo??''} items={{'':'全部价格',promo:'有活动',free:'限时免费',discount:'折扣中'}} onChange={promo=>update({promo})}/>
      <Button variant="ghost" onClick={()=>update({q:undefined,realm:undefined,cap:undefined,effort:undefined,promo:undefined,sort:undefined})}>重置</Button>
      <Refresh query={{isFetching:catalog.isFetching,refetch:reload}}>刷新目录</Refresh>
    </div>
    {catalog.error?<Problem error={catalog.error} retry={reload} title="模型目录读取失败"/>:catalog.isPending?<Loading/>:
      <Section title="模型目录" description="可用性依据模型锁与最近的请求结果。点击列名排序。" tools={<span className="note">{rows.length} / {all.length} 个模型</span>}>
        <DataTable id="models" label="模型目录" rows={rows} empty={all.length?'没有符合筛选条件的模型':'上游未返回模型'} columns={[
          {title:'模型',value:m=>m.id,cell:m=><ModelName model={m}/>},
          {title:'状态',cell:m=>{const label=availability(m.id,overview.data?.model_locks??[],metrics.data?.recent??[]);return <Badge variant={label==='可用'?'success':label==='待验证'?'secondary':'warning'}>{label}</Badge>}},
          {title:'能力',cell:m=><div className="toolbar">{m.is_default&&<Badge variant="info">默认</Badge>}{m.supports_tool_call&&<Badge variant="outline">工具</Badge>}{m.supports_images&&<Badge variant="outline">视觉</Badge>}{m.supports_reasoning&&<Badge variant="outline">推理</Badge>}</div>},
          {title:'积分倍率',value:price,align:'right',cell:m=><div title={m.promo_note}><b>{m.promo_credits||m.credits||'—'}</b>{m.promo_credits && m.credits && <s className="note ml-1">{m.credits}</s>}{m.promo_label&&<div className="note">{m.promo_label}</div>}</div>},
          {title:'思考档',value:m=>m.default_effort,cell:m=><div>{m.supported_efforts?.join(' / ') || (m.supports_reasoning?'固定档':'不支持')}{m.can_disable_thinking?' / 可关':''}{m.default_effort && <div className="note">默认 {m.default_effort}</div>}</div>},
          {title:'上下文',value:m=>m.context_length,align:'right',cell:m=>fmt(m.context_length)},
          {title:'输出上限',value:m=>m.max_output_tokens,align:'right',cell:m=><Output model={m} probe={measured[m.id]??measured[m.id.slice(m.id.indexOf(':')+1)]}/>},
        ]}/>
        {(probes.error||metrics.error)&&<p className="note mt-3">部分实测值或近期请求数据暂不可用。</p>}
      </Section>}
  </>
}
