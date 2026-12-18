import { create } from 'zustand'
import { z } from 'zod'

// Keep the existing browser preferences when upgrading from the embedded JS panel.
export function load(key: string) {
  try { return localStorage.getItem(key) } catch { return null }
}
export function save(key: string, value: string) {
  try {
    if (value) localStorage.setItem(key, value)
    else localStorage.removeItem(key)
  } catch { /* browsers may disallow storage */ }
}

const theme = z.enum(['auto','light','dark'])
export type Theme = z.infer<typeof theme>
type Remarks = Record<string, string>
function readRemarks(): Remarks {
  try { return z.record(z.string(), z.string()).parse(JSON.parse(load('wb2api.remarks.v1') || '{}')) }
  catch { return {} }
}
export function nameOf(remarks: Remarks, uid: string, nickname?: string) {
  const key = uid.slice(0,8)
  const label = Object.hasOwn(remarks, key) && remarks[key]?.trim()
  return label ? `${label}（${nickname || key}）` : nickname || key
}

interface Preferences {
  theme: Theme
  setTheme: (mode: Theme) => void
  remarks: Remarks
  setRemarks: (remarks: Remarks) => void
  folded: boolean
  toggleExpiry: () => void
  sort: string
  setSort: (sort: string) => void
}
export const usePreferences = create<Preferences>((set) => ({
  theme: theme.catch('auto').parse(load('wb2api.theme')),
  setTheme: theme => { save('wb2api.theme', theme); set({theme}) },
  remarks: readRemarks(),
  setRemarks: remarks => { save('wb2api.remarks.v1', JSON.stringify(remarks)); set({remarks}) },
  folded: load('wb2api.expfold.v1') === '1',
  toggleExpiry: () => set(({folded}) => { save('wb2api.expfold.v1', folded ? '0' : '1'); return {folded: !folded} }),
  sort: load('pkSortMode') === 'size_desc' ? 'size_desc' : 'end_asc',
  setSort: sort => { save('pkSortMode', sort); set({sort}) },
}))
