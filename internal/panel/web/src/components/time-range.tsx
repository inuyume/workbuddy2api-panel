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
  return <div className="toolbar max-w-full">
    <CalendarDays className="size-4 text-muted-foreground max-sm:hidden" aria-hidden/>
    <Choice label="时间范围" value={range} onChange={select} items={ranges}/>
    {range==='custom' && <FieldGroup className="grid w-full min-w-0 max-w-full grid-cols-1 gap-2 sm:w-[29rem] sm:grid-cols-2">
      <Field className="min-w-0" data-invalid={invalid}><FieldLabel htmlFor="from">起始时间</FieldLabel><Input type="datetime-local" id="from" name="from" aria-invalid={invalid} value={from ?? ''} onChange={e=>update({from:e.target.value || undefined})}/></Field>
      <Field className="min-w-0" data-invalid={invalid}><FieldLabel htmlFor="to">结束时间</FieldLabel><Input type="datetime-local" id="to" name="to" aria-invalid={invalid} value={to ?? ''} onChange={e=>update({to:e.target.value || undefined})}/></Field>
      {invalid && <FieldError className="col-span-full">请填写有效时间，起始时间不能晚于结束时间。</FieldError>}
    </FieldGroup>}
  </div>
}
