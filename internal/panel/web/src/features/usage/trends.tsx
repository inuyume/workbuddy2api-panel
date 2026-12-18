import { useMemo } from 'react'
import { Bar, BarChart, CartesianGrid, Line, LineChart, ReferenceLine, XAxis, YAxis } from 'recharts'
import { ChartContainer, ChartTooltip } from '@/components/ui/chart'
import { NoData, Section, Segments } from '@/components/common'
import { compact, fmt } from '@/lib/format'
import { useFilters } from '@/lib/search'
import { timeline, type Point, type Tick } from './data'

const config={input:{label:'输入',color:'var(--chart-1)'},output:{label:'输出',color:'var(--chart-2)'},cost:{label:'扣除积分',color:'var(--chart-3)'}}
const axis={tickLine:false,axisLine:false,tickMargin:8,fontSize:11}
function Detail({tick}:{tick?:Tick}) {
  if(!tick) return null
  return <div className="chart-tip"><b>{tick.label}</b>{tick.requests>0 && <dl className="info-list">
    <div><dt>输入</dt><dd>{fmt(tick.input)}</dd></div><div><dt>输出</dt><dd>{fmt(tick.output)}</dd></div>
    <div><dt>扣除积分</dt><dd>{tick.cost===null?'无样本':fmt(tick.cost)}</dd></div>
    <div><dt>调用尝试</dt><dd>{fmt(tick.requests)}</dd></div>
  </dl>}</div>
}

export default function Trends({points}:{points:Point[]}) {
  const [{grouping},update]=useFilters()
  const {ticks,peak,step,daily,canShowHours}=useMemo(()=>timeline(points,grouping),[points,grouping])
  if(!peak) return <NoData title="当前时段暂无用量">选择更长的时间范围，或在首次调用后刷新。</NoData>
  const sampled=ticks.filter(t=>t.requests)
  const average=sampled.reduce((sum,t)=>sum+t.total,0)/Math.max(1,sampled.length)
  const xAxis=<XAxis {...axis} dataKey="time" type="number" domain={[ticks[0].time-step/2,ticks.at(-1)!.time+step/2]} ticks={sampled.map(t=>t.time)} minTickGap={46} tickFormatter={(v:number)=>{
    const time=new Date(v).toISOString();return daily?time.slice(5,10):time.slice(5,10)+' '+time.slice(11,16)
  }}/>
  const yAxis=<YAxis {...axis} width={53} tickFormatter={compact} tickCount={4}/>
  const grid=<CartesianGrid vertical={false} stroke="var(--border)" strokeDasharray="3 4"/>
  const hasCredit=ticks.some(t=>t.cost!==null)
  return <Section title="用量与消耗" description={`${daily?'每日':'每小时'}峰值 ${compact(peak.total)} Token（${peak.label}），有请求时段均值 ${compact(average)}`}
    tools={canShowHours?<Segments label="统计粒度" items={{hour:'按小时',day:'按天'}} value={daily?'day':'hour'} onChange={grouping=>update({grouping})}/>:<span className="note">按天汇总</span>}>
    <div className="trend-legend"><h3>Token</h3><span><i/>输入</span><span><i/>输出</span><span>┄ 均值</span></div>
    <ChartContainer config={config} className="aspect-auto h-[214px] w-full">
      <BarChart data={ticks} syncId="usage" accessibilityLayer aria-label="输入和输出 Token 趋势" margin={{top:12,right:12}} maxBarSize={36}>
        {grid}{xAxis}{yAxis}
        <ChartTooltip content={({payload})=><Detail tick={payload?.[0]?.payload}/>}/>
        <Bar isAnimationActive={false} dataKey="input" stackId="tokens" fill="var(--color-input)"/>
        <Bar isAnimationActive={false} dataKey="output" stackId="tokens" radius={[3,3,0,0]} fill="var(--color-output)"/>
        <ReferenceLine y={average} strokeDasharray="5 4" stroke="var(--muted-foreground)"/>
      </BarChart>
    </ChartContainer>
    <div className="trend-legend mt-5"><h3>扣除积分</h3><span className="note">{hasCredit?'仅展示有积分记录的时段':'当前时段无积分样本'}</span></div>
    {hasCredit && <ChartContainer config={config} className="aspect-auto h-32 w-full">
      <LineChart data={ticks} syncId="usage" accessibilityLayer aria-label="积分消耗趋势" margin={{top:12,right:12}}>
        {grid}{xAxis}{yAxis}
        <ChartTooltip filterNull={false} content={({payload})=><Detail tick={payload?.[0]?.payload}/>}/>
        <Line isAnimationActive={false} dataKey="cost" stroke="var(--color-cost)" strokeWidth={2} dot={{r:2,fill:'var(--color-cost)',strokeWidth:0}}/>
      </LineChart>
    </ChartContainer>}
  </Section>
}
