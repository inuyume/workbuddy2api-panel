import { useMemo, type ReactNode } from 'react'
import { getCoreRowModel, getPaginationRowModel, getSortedRowModel, useReactTable, type ColumnDef } from '@tanstack/react-table'
import { ArrowDown,ArrowUp,ChevronsUpDown,ChevronLeft,ChevronRight } from 'lucide-react'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Button } from '@/components/ui/button'
import { useFilters } from '@/lib/search'
import { NoData } from './common'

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
  const sortId=sort.replace(/^-/,'')
  const defs=useMemo<ColumnDef<T>[]>(()=>columns.map(c=>({id:c.title,header:c.title,accessorFn:c.value,sortUndefined:'last',sortingFn:'basic'})),[columns])
  const table=useReactTable({data:rows, columns:defs,
    state:{sorting:columns.some(c=>c.title===sortId && c.value)?[{id:sortId,desc:sort.startsWith('-')}]:[],pagination:{pageIndex:index,pageSize}},
    onSortingChange: next => {
      const [col] = typeof next==='function' ? next(table.getState().sorting) : next
      update({sort:{...filters.sort,[id]:col ? `${col.desc?'-':''}${col.id}` : ''},page:{...filters.page,[id]:1}})
    },
    autoResetPageIndex:false,enableMultiSort:false,
    getCoreRowModel:getCoreRowModel(),getSortedRowModel:getSortedRowModel(),getPaginationRowModel:getPaginationRowModel(),
  })
  const page=(n:number)=>update({page:{...filters.page,[id]:n}})
  if(!rows.length) return <NoData title={empty}/>
  return <div className="data-grid">
    <Table aria-label={label}>
      <TableHeader><TableRow>{table.getFlatHeaders().map(({column},i)=>{
        const dir=column.getIsSorted()
        const Icon=dir==='asc'?ArrowUp:dir==='desc'?ArrowDown:ChevronsUpDown
        return <TableHead key={column.id} scope="col" data-align={columns[i].align} aria-sort={dir?(dir==='asc'?'ascending':'descending'):undefined}>
          {column.getCanSort()?<button type="button" onClick={column.getToggleSortingHandler()}>{column.id}<Icon aria-hidden/></button>:column.id}
        </TableHead>
      })}</TableRow></TableHeader>
      <TableBody>{table.getRowModel().rows.map(row=><TableRow key={row.id}>{columns.map(c=><TableCell key={c.title} data-label={c.title} data-align={c.align}>{c.cell ? c.cell(row.original) : c.value?.(row.original) ?? '—'}</TableCell>)}</TableRow>)}</TableBody>
    </Table>
    {table.getPageCount()>1 && <div className="toolbar mt-4 justify-end"><span className="note">共 {rows.length} 条，第 {index+1} / {table.getPageCount()} 页</span>
      <Button size="icon" variant="outline" aria-label="上一页" disabled={!index} onClick={()=>page(index)}><ChevronLeft aria-hidden/></Button>
      <Button size="icon" variant="outline" aria-label="下一页" disabled={!table.getCanNextPage()} onClick={()=>page(index+2)}><ChevronRight aria-hidden/></Button></div>}
  </div>
}
