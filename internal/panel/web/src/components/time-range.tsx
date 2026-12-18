import { CalendarDays } from 'lucide-react'
import { useFilters } from '@/lib/search'
import { localInput, rangeQuery, type Range, ranges } from '@/lib/range'
import { Input } from '@/components/ui/input'
import { Field,FieldError,FieldGroup,FieldLabel } from '@/components/ui/field'
import { Choice } from './common'

export function TimeRange({defaultRange='72'}:{defaultRange?:Range}) {
  const [filters,update]=useFilters()
  const {range=defaultRange,from,to}=filters
  const invalid = !rangeQuery(filters,'usage')
  function select(value:string) {
    const custom=value==='custom'
    const start=new Date();start.setHours(0,0,0,0)
    update({ range:value as Range, from:custom ? localInput(start) : undefined, to:custom ? localInput(new Date()) : undefined })
  }
  return <div className="toolbar">
    <CalendarDays className="size-4 text-muted-foreground max-sm:hidden" aria-hidden/>
    <Choice label="时间范围" value={range} onChange={select} items={ranges}/>
    {range==='custom' && <FieldGroup className="w-auto flex-wrap items-center gap-2 sm:flex-row">
      <Field className="w-auto" data-invalid={invalid}><FieldLabel className="sr-only" htmlFor="from">起始时间</FieldLabel><Input type="datetime-local" id="from" name="from" aria-invalid={invalid} value={from ?? ''} onChange={e=>update({from:e.target.value || undefined})}/></Field>
      <Field className="w-auto" data-invalid={invalid}><FieldLabel className="sr-only" htmlFor="to">结束时间</FieldLabel><Input type="datetime-local" id="to" name="to" aria-invalid={invalid} value={to ?? ''} onChange={e=>update({to:e.target.value || undefined})}/></Field>
      {invalid && <FieldError>请填写有效时间，起始时间不能晚于结束时间。</FieldError>}
    </FieldGroup>}
  </div>
}
