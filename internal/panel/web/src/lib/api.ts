import { MutationCache, QueryClient, queryOptions } from '@tanstack/react-query'
import { create } from 'zustand'
import { toast } from '@/components/ui/toast'
import { load, save } from '@/stores/preferences'
import type { Metrics, Overview, PackageAccount } from './types'

export const useLocked = create(() => false)
let key = load('wb2api.key') || ''
export function changeKey(value: string) {
  key = value
  save('wb2api.key', value)
}

export class APIError extends Error {
  constructor(public status: number, message: string) { super(message) }
}

async function authorizedFetch(path: string, init: RequestInit, credential = key) {
  const headers = new Headers()
  if (credential) headers.set('Authorization', `Bearer ${credential}`)
  if (typeof init.body === 'string') headers.set('Content-Type', 'application/json')
  const endpoint=path==='/v1/generation/models'?path:`/panel/api/${path}`
  const response = await fetch(endpoint, { ...init, headers, cache: 'no-store', redirect: 'error' })
  if (response.status === 401) {
    // Ignore late responses from before a successful key rotation.
    if (credential === key) useLocked.setState(true)
    throw new APIError(401, '访问密钥无效，请重新输入。')
  }
  if (!response.ok) {
    const result = await response.json().catch(() => null)
    throw new APIError(response.status, result?.error?.message || result?.error || `请求失败 (HTTP ${response.status})`)
  }
  return response
}

async function request<T>(path: string, init: RequestInit, credential = key): Promise<T> {
  return (await authorizedFetch(path,init,credential)).json()
}

export async function downloadHistory(kind:'tasks'|'requests', params:URLSearchParams) {
  const response=await authorizedFetch(`history/export?kind=${kind}&${params}`,{})
  const file=await response.blob()
  if (!file.size) { notify('所选范围没有可导出的记录','info');return }
  const link=document.createElement('a')
  link.href=URL.createObjectURL(file)
  link.download=`${kind}-${new Date().toISOString().slice(0,10)}.ndjson`
  link.click()
  setTimeout(()=>URL.revokeObjectURL(link.href),30000)
}

export const get = <T>(path: string, signal?: AbortSignal) => request<T>(path, {signal})
export const post = <T = { ok: boolean }>(path: string, data?: unknown) =>
  request<T>(path, {method: 'POST', body: data instanceof FormData ? data : JSON.stringify(data)})
export const accountPath = (uid: string, action: string) => `accounts/${encodeURIComponent(uid)}/${action}`

export const client = new QueryClient({
  defaultOptions: {
    queries: { retry: false, staleTime: 15_000, refetchOnWindowFocus: false },
    mutations: { retry: false, gcTime: 0 },
  },
  mutationCache: new MutationCache({ onError: error => {
    if (!(error instanceof APIError && error.status === 401)) toast.add({type:'error',title:'操作失败',description:error.message})
  } }),
})

export async function unlock(value: string) {
  const overview = await request<Overview>('overview', {}, value)
  client.clear()
  changeKey(value)
  client.setQueryData(['overview'], overview)
  useLocked.setState(false)
}

export const overviewQuery = queryOptions({queryKey:['overview'], queryFn: ({signal}) => get<Overview>('overview',signal)})
export const metricsQuery = queryOptions({queryKey:['request_metrics'], queryFn: ({signal}) => get<Metrics>('request_metrics',signal)})
// Both expiry surfaces share the result. Reading this endpoint contacts every account.
export const packagesQuery = queryOptions({queryKey:['packages'], queryFn: () => get<{accounts: PackageAccount[]}>('packages'), staleTime: Infinity, refetchOnReconnect:false})

export function refreshAccounts() {
  void client.invalidateQueries({queryKey:['overview']})
  void client.invalidateQueries({queryKey:['packages'], refetchType:'none'})
}

export function notify(title: string, type: 'success' | 'info' | 'error' | 'warning' = 'success') {
  toast.add({title,type})
}

export async function copyText(value: string) {
  try {
    if (navigator.clipboard) await navigator.clipboard.writeText(value)
    else {
      const field = document.createElement('textarea')
      field.value = value
      field.style.cssText = 'position:fixed;opacity:0'
      const root = document.querySelector('[role="dialog"]') || document.body
      root.appendChild(field)
      try { field.select(); if (!document.execCommand('copy')) throw new Error() }
      finally { field.remove() }
    }
    notify('已复制到剪贴板')
  } catch { notify('复制失败，请手动选择复制。','error') }
}
