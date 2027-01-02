import { useMemo, type ReactNode } from 'react'
import { getCoreRowModel, getPaginationRowModel, getSortedRowModel, useReactTable, type ColumnDef } from '@tanstack/react-table'
import { ArrowDown,ArrowUp,ChevronsUpDown,ChevronLeft,ChevronRight } from 'lucide-react'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Button } from '@/components/ui/button'
import { useFilters } from '@/lib/search'
import { Choice, NoData } from './common'

export interface Column<T> {
  title:string
  value?:(row:T)=>string|number|undefined
  cell?:(row:T)=>ReactNode
  align?:'right'
}

// The URL stores one column/order and page per table, including when two lists share a screen.
export function DataTable<T>({id,label,rows,columns,initialSort='',empty='暂无数据'}:{
  id:string;label:string;rows:T[];columns:Column<T>[];initialSort?:string;empty?:string
}) {
  const [filters,update]=useFilters()
  const pageSize=15
  const index=Math.max(0,Math.min((filters.page?.[id] ?? 1)-1,Math.ceil(rows.length/pageSize)-1))
  const sort=filters.sort?.[id] ?? initialSort
  const requested=sort.replace(/^-/,'')
  const sortId=columns.some(c=>c.title===requested && c.value)?requested:''
  const defs=useMemo<ColumnDef<T>[]>(()=>columns.map(c=>({id:c.title,header:c.title,accessorFn:c.value,sortUndefined:'last',sortingFn:'basic'})),[columns])
  const table=useReactTable({data:rows, columns:defs,
    state:{sorting:sortId?[{id:sortId,desc:sort.startsWith('-')}]:[],pagination:{pageIndex:index,pageSize}},
    onSortingChange: next => {
      const [col] = typeof next==='function' ? next(table.getState().sorting) : next
      update({sort:{...filters.sort,[id]:col ? `${col.desc?'-':''}${col.id}` : ''},page:{...filters.page,[id]:1}})
    },
    autoResetPageIndex:false,enableMultiSort:false,
    getCoreRowModel:getCoreRowModel(),getSortedRowModel:getSortedRowModel(),getPaginationRowModel:getPaginationRowModel(),
  })
  const page=(n:number)=>update({page:{...filters.page,[id]:n}})
  if(!rows.length) return <NoData title={empty}/>
  const compact=id==='usage'||id==='credits'||id==='requests'||id==='task-runs'
  const sortable=columns.filter(c=>c.value)
  return <div className="data-grid" data-compact={compact||undefined}>
    {compact && <div className="toolbar sm:hidden">
      <Choice label={`${label}排序列`} value={sortId} items={{'':'默认排序',...Object.fromEntries(sortable.map(c=>[c.title,`按${c.title}排序`]))}}
        onChange={name=>update({sort:{...filters.sort,[id]:name?`-${name}`:''},page:{...filters.page,[id]:1}})}/>
      {sortId && <Button variant="ghost" onClick={()=>update({sort:{...filters.sort,[id]:sort===sortId?`-${sortId}`:sortId},page:{...filters.page,[id]:1}})}>
        {sort===sortId?<><ArrowUp aria-hidden data-icon="inline-start"/>升序</>:<><ArrowDown aria-hidden data-icon="inline-start"/>降序</>}
      </Button>}
    </div>}
    <Table aria-label={label}>
      <TableHeader><TableRow>{table.getFlatHeaders().map(({column},i)=>{
        const dir=column.getIsSorted()
        const Icon=dir==='asc'?ArrowUp:dir==='desc'?ArrowDown:ChevronsUpDown
        const align=columns[i].align
        return <TableHead key={column.id} scope="col" data-align={align} className={align==='right'?'text-right':undefined} aria-sort={dir?(dir==='asc'?'ascending':'descending'):undefined}>
          {column.getCanSort()?<button type="button" onClick={column.getToggleSortingHandler()}>{align==='right' && <Icon aria-hidden/>}{column.id}{!align && <Icon aria-hidden/>}</button>:column.id}
        </TableHead>
      })}</TableRow></TableHeader>
      <TableBody>{table.getRowModel().rows.map(row=><TableRow key={row.id}>{columns.map(c=><TableCell key={c.title} data-label={c.title} data-align={c.align}>{c.cell ? c.cell(row.original) : c.value?.(row.original) ?? '—'}</TableCell>)}</TableRow>)}</TableBody>
    </Table>
    {table.getPageCount()>1 && <div className="toolbar mt-4 justify-end"><span className="note">共 {rows.length} 条，第 {index+1} / {table.getPageCount()} 页</span>
      <Button size="icon" variant="outline" aria-label="上一页" disabled={!index} onClick={()=>page(index)}><ChevronLeft aria-hidden/></Button>
      <Button size="icon" variant="outline" aria-label="下一页" disabled={!table.getCanNextPage()} onClick={()=>page(index+2)}><ChevronRight aria-hidden/></Button></div>}
  </div>
}
