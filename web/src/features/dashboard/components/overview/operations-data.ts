import { useRef } from 'react'
import { useQuery } from '@tanstack/react-query'

import { api } from '@/lib/api'
import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { requireServerSuccess } from '@/lib/server-error-message'

export type Totals = {
  Calls: number
  Failures: number
  Refunds: number
  Quota: number
  Purchased: number
  Purchase: number
  Known: number
  Reference: number
  Seconds: number
}
export type Point = Totals & { Bucket: number; Credit: number; Missing: number }
export type Breakdown = Totals & {
  Label: string
  Entity: number
  Balance: number | null
}
export type Report = {
  Start: number
  End: number
  Step: number
  Unit: number
  ErrorsEnabled: boolean
  Current: Point
  Previous: Point
  Trend: Point[]
  Models: Breakdown[] | null
  Customers: Breakdown[] | null
  Channels: Breakdown[] | null
  Payments:
    | { Method: string; Credit: number; Missing: number; Orders: number }[]
    | null
}
type GrowthPeriod = {
  NewUsers: number
  Active: number
  First: number
  Repeat: number
}
export type Growth = {
  Today: GrowthPeriod
  Yesterday: GrowthPeriod
  Total: number
  Registered: number
  Called: number
  Paid: number
}
export type Live = {
  Concurrent: number
  Online: number
  Calls: number
  Failures: number
  Output: number
  Wait: number
  Streams: number
  History: number[]
  Cluster: boolean
  System: { CPUUsage: number; MemoryUsage: number; DiskUsage: number } | null
  InUse: number
  MaxOpen: number
}
export type Channel = {
  Id: number
  Name: string
  Status: number
  Balance: number
  BalanceUpdatedTime: number
 Manual?:boolean
 Risk?:string
 Pending?:number
 RateLimited?: boolean
 BelowCost?: boolean
 SyncFailed?: boolean
  TestTime: number
  ResponseTime: number
}
export type Funding = {
  Channels: Channel[] | null
  Outstanding: number
  Week: Totals
  Stuck: number
  Unit: number
}
export type Period = { from: string; to: string }
export function useOperations<T>(
  path: string,
  interval: number,
  period?: Period
) {
  const manual = useRef(false)
  const query = useQuery({
    queryKey: ['admin-operations-v2', path, period],
    queryFn: async ({ signal }) =>
      requireServerSuccess(
        (
          await api.get<{ success: boolean; data: T }>(
            `/api/admin/analytics/${path}`,
            { params: manual.current ? { ...period, refresh: 1 } : period, signal }
          )
        ).data
      ).data,
    staleTime: interval || 5000,
    refetchInterval: interval || false,
    refetchIntervalInBackground: false,
    retry: 1,
    meta: { errorToast: false },
  })
  async function refreshNow() {
    manual.current = true
    try {
      return await query.refetch()
    } finally {
      manual.current = false
    }
  }
  return { ...query, refreshNow }
}
export function dayKey(offset = 0) {
  return new Date(Date.now() + 28800000 + offset * 86400000)
    .toISOString()
    .slice(0, 10)
}
export function money(value?: number | null) {
  return value == null
    ? '—'
    : formatBillingCurrencyFromUSD(value, {
        abbreviate: false,
        digitsSmall: 4,
        digitsLarge: 2,
        locale: 'en-US',
      })
}
export function percent(n?: number | null) {
  return n == null ? '—' : `${(n * 100).toFixed(2)}%`
}
export function purchased(t?: Totals) {
  return !!t && t.Calls > 0 && t.Purchased === t.Calls && !t.Refunds
}
export function costs(t: Totals | undefined, reference: boolean) {
  if (!t || t.Refunds) return null
  if (!t.Calls) return 0
  if (reference) return t.Known === t.Calls ? t.Reference : null
  return purchased(t) ? t.Purchase : null
}
export function values(
  p: Point,
  unit: number,
  reference: boolean,
  errors: boolean
) {
  const cost = costs(p, reference)
  const revenue = p.Quota / unit
  return [
    cost == null ? null : revenue - cost,
    p.Missing ? null : p.Credit / unit,
    revenue,
    cost,
    p.Calls + (errors ? p.Failures : 0),
  ]
}
export function margin(t: Totals, unit: number, reference: boolean) {
  const cost = costs(t, reference)
  return cost == null || t.Quota <= 0 ? null : 1 - (cost * unit) / t.Quota
}
