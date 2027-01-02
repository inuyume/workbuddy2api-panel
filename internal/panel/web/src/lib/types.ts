export interface Identity {
  uid: string
  nickname?: string
  realm?: string
}

export interface ModelLock {
  model: string
  realm: string
  state: 'locked' | 'starved' | 'partial'
  reason?: string
  total: number
  locked: number
  servable: number
  unlock_at?: string
  fully_unlock_at?: string
}

export interface Account extends Identity {
  enterprise?: boolean
  paused?: boolean
  disabled?: boolean
  disabled_reason?: string
  needs_login?: boolean
  token_expires_at?: number
  cooling?: boolean
  cool_remaining_sec?: number
  cool_kind?: string
  breaker_until?: string
  degrade_until?: string
  reason?: string
  credits: number
  credits_total?: number
  credits_expiring?: number
  credits_expiry_buckets?: { date: string; expires_at?: string; remain: number }[]
  credits_earliest_expiry?: string
  credits_earliest_remaining?: number
  checkin_done?: boolean
  success_count?: number
  err_total?: number
  in_flight: number
  last_success?: string
  last_err?: string
  token_usage?: { request_count?: number; total_tokens?: number; last_latency_ms?: number; last_tokens_per_second?: number }
  model_costs?: { model: string; cost_per_1k: number }[]
  rate_limited_models?: { model: string; kind: string; reason?: string; reset_at?: string; until?: string }[]
}

export interface Overview {
  version: string
  auth_required: boolean
  redis_mode: string
  uptime_sec: number
  sticky_sessions: number
  total: number
  healthy: number
  cooling: number
  disabled: number
  paused: number
  in_flight_full: number
  accounts: Account[] | null
  model_locks: ModelLock[] | null
  balance_refresh_sec: number
  expiring_soon_sec?: number
  balance_refreshed_at: string
}

export interface CacheStats {
  cache_hit_tokens?: number
  cache_miss_tokens?: number
}

export interface RequestEvent extends CacheStats {
  time: string
  request_id: string
  path: string
  account?: string
  model?: string
  status: number
  outcome: string
  failure_kind?: string
  failure_reason?: string
  duration_ms: number
  ttfb_ms?: number
  attempts?: number
  total_tokens?: number
  completion_tokens?: number
  prompt_tokens?: number
  credit?: number
  credit_known: boolean
  client_ip?: string
  user_agent?: string
}

export interface Metrics {
  started_at: string
  completed: number
  success_rate: number
  http_success_rate: number
  avg_duration_ms: number
  in_flight: number
  recent: RequestEvent[] | null
  archive: { enabled: boolean; bytes: number; dropped_writes: number; last_error?: string; backend?: string }
}

export interface CreditPackage {
  name: string
  package_code?: string
  size: number
  used: number
  remain: number
  created_at?: string
  end_time?: string
  expires_at?: number
}

export interface PackageAccount extends Identity {
  size: number
  remain: number
  error?: string
  packages: CreditPackage[] | null
}

export interface ConfigResponse {
  path: string
  config: Record<string, unknown> & { panel?: { package_detail_limit?: number } }
}
