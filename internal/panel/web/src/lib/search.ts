import { useNavigate, useSearch } from '@tanstack/react-router'
import { z } from 'zod'

const text = z.string().optional().catch(undefined)
export const searchSchema = z.object({
  range: z.coerce.string().pipe(z.enum(['today','24','72','168','720','0','custom'])).optional().catch(undefined),
  from: text, to: text, q: text, tab: text, realm: text, cap: text, promo: text, effort: text,
  outcome: text, status: text, channel: text, detail: text, grouping: text,
  taskType: text, taskStatus: text, taskAccount: text,
  creditLimit: z.coerce.number().refine(n => [100,300,1000].includes(n)).optional().catch(undefined),
  limit: z.coerce.number().refine(n => [100,300,1000].includes(n)).optional().catch(undefined),
  sort: z.record(z.string(), z.string()).optional().catch(undefined),
  page: z.record(z.string(), z.number().int().positive()).optional().catch(undefined),
})
export type Filters = z.output<typeof searchSchema>

export function useFilters() {
  const filters: Filters = useSearch({from:'__root__'})
  const navigate = useNavigate()
  function update(patch: Partial<Filters>) {
    void navigate({to:'.', search: (prev:Filters) => ({...prev, page: undefined, ...patch}), replace:true, resetScroll:false})
  }
  return [filters, update] as const
}
