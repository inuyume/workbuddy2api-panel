import { useState, type ReactElement, type ReactNode } from 'react'
import { AlertCircle, ChartNoAxesCombined, RefreshCw, Search } from 'lucide-react'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle,AlertDialogTrigger } from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@/components/ui/empty'
import { InputGroup, InputGroupAddon, InputGroupInput } from '@/components/ui/input-group'
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { useFilters } from '@/lib/search'

export function Section({title, description, tools, children}: {title: ReactNode; description?: ReactNode; tools?: ReactNode; children: ReactNode}) {
  return <Card className="min-w-0">
    <CardHeader className="flex flex-wrap items-center justify-between gap-3">
      <div className="min-w-0"><CardTitle><h2>{title}</h2></CardTitle>{description && <div className="note mt-1">{description}</div>}</div>
      {tools && <div className="toolbar">{tools}</div>}
    </CardHeader>
    <CardContent className="min-w-0">{children}</CardContent>
  </Card>
}

export function Loading() {
  return <div role="status" className="grid gap-4"><span className="sr-only">加载中…</span><Skeleton className="h-8 w-40"/><Skeleton className="h-32"/><Skeleton className="h-60"/></div>
}

export function Problem({error, retry, title='读取失败'}: {error: Error; retry?:()=>unknown; title?:string}) {
  return <Alert variant="destructive"><AlertCircle aria-hidden/><AlertTitle>{title}</AlertTitle><AlertDescription>
    <p className="wrap-anywhere">{error.message}</p>{retry && <Button variant="outline" size="sm" onClick={()=>retry()}>重新读取</Button>}
  </AlertDescription></Alert>
}

export function NoData({title='暂无数据',children}: {title?:string;children?:ReactNode}) {
  return <Empty><EmptyHeader><EmptyMedia variant="icon"><ChartNoAxesCombined aria-hidden/></EmptyMedia><EmptyTitle>{title}</EmptyTitle>{children && <EmptyDescription>{children}</EmptyDescription>}</EmptyHeader></Empty>
}

export function Refresh({query, children='刷新'}:{query:{isFetching:boolean;refetch:()=>unknown};children?:ReactNode}) {
  return <Button variant="outline" disabled={query.isFetching} onClick={()=>query.refetch()}>{query.isFetching ? <Spinner data-icon="inline-start"/> : <RefreshCw data-icon="inline-start" aria-hidden/>}{children}</Button>
}

export function Choice({label,value,items,onChange,id}:{label:string;value:string;items:Record<string,string>;onChange:(value:string)=>void;id?:string}) {
  const options = Object.entries(items).map(([value,label])=>({value,label}))
  return <Select items={options} value={value} onValueChange={v=>{if(v!=null) onChange(v)}}>
    <SelectTrigger aria-label={label} id={id}><SelectValue/></SelectTrigger>
    <SelectContent alignItemWithTrigger={false}><SelectGroup>{options.map(option=><SelectItem key={option.value} value={option.value}>{option.label}</SelectItem>)}</SelectGroup></SelectContent>
  </Select>
}

export function Segments({label,value,items,onChange}:{label:string;value:string;items:Record<string,string>;onChange:(v:string)=>void}) {
  return <ToggleGroup aria-label={label} value={[value]} onValueChange={v=>{if(v.length) onChange(v[0])}} spacing={1} size="sm" className="segments">
    {Object.entries(items).map(([key,label])=><ToggleGroupItem key={key} value={key}>{label}</ToggleGroupItem>)}
  </ToggleGroup>
}

export function FilterInput({label}:{label:string}) {
  const [filters,update]=useFilters()
  return <InputGroup className="min-w-36 flex-1 sm:min-w-52"><InputGroupInput name="q" type="search" aria-label={label} autoComplete="off" spellCheck={false} placeholder={`${label}…`} value={filters.q ?? ''} onChange={e=>update({q:e.target.value || undefined})}/><InputGroupAddon><Search aria-hidden/></InputGroupAddon></InputGroup>
}

export function Confirm({title,description,onAccept,children,variant='default'}: {title:string;description:ReactNode;onAccept:()=>void;children:ReactElement;variant?:'default'|'destructive'}) {
  const [open,setOpen]=useState(false)
  return <AlertDialog open={open} onOpenChange={setOpen}><AlertDialogTrigger render={children}/><AlertDialogContent>
    <AlertDialogHeader><AlertDialogTitle>{title}？</AlertDialogTitle><AlertDialogDescription>{description}</AlertDialogDescription></AlertDialogHeader>
    <AlertDialogFooter><AlertDialogCancel>取消</AlertDialogCancel><AlertDialogAction variant={variant} onClick={()=>{setOpen(false);onAccept()}}>{title}</AlertDialogAction></AlertDialogFooter>
  </AlertDialogContent></AlertDialog>
}

export function Stats({items}:{items: { label: ReactNode; key?:string; value: ReactNode; note?:ReactNode }[]}) {
  return <dl className="stats">{items.map(({label,value,note,key})=><div key={key??String(label)}><dt>{label}</dt><dd>{value}</dd>{note && <dd className="note">{note}</dd>}</div>)}</dl>
}
