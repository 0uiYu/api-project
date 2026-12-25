export type AdminOverviewRange = '7d' | '30d'

export type AdminOverviewTrendTab = 'money' | 'token' | 'user'

export interface AdminOverviewToday {
  new_users: number
  new_users_delta_pct: number
  input_tokens: number
  output_tokens: number
  total_tokens: number
  tokens_delta_pct: number
  revenue_usd: number
  revenue_delta_pct: number
  consumed_usd: number
  profit_usd: number
  profit_delta_pct: number
  profit_margin_pct: number
  orders: number
}

export interface AdminOverviewLiveResponse {
  today: AdminOverviewToday
  updated_at: number
}

export interface AdminOverviewTokens {
  input: number
  output: number
  total: number
  delta_pct: number
}

export interface AdminOverviewTotals {
  users_total: number
  users_delta_pct: number
  tokens: AdminOverviewTokens
  revenue_usd: number
  revenue_delta_pct: number
  consumed_usd: number
  profit_usd: number
  profit_delta_pct: number
  profit_margin_pct: number
  orders: number
}

export interface AdminOverviewTrend {
  dates: string[]
  money: {
    revenue_usd: number[]
    consumed_usd: number[]
  }
  token: {
    input: number[]
    output: number[]
  }
  user: {
    new_users: number[]
  }
}

export interface AdminOverviewTopModel {
  model: string
  is_other: boolean
  tokens: number
  cost_usd: number
  share_pct: number
}

export interface AdminOverviewNewUsers7d {
  dates: string[]
  values: number[]
}

export interface AdminOverviewChannelHealth {
  id: number
  name: string
  calls: number
  success_rate: number
  status: 'good' | 'warn' | string
}

export interface AdminOverviewSummaryResponse {
  range: AdminOverviewRange
  totals: AdminOverviewTotals
  trend: AdminOverviewTrend
  top_models: AdminOverviewTopModel[]
  new_users_7d: AdminOverviewNewUsers7d
  channel_health: AdminOverviewChannelHealth[]
  updated_at: number
}
