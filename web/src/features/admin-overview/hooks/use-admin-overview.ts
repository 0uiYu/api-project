import { keepPreviousData, useQuery } from '@tanstack/react-query'

import { getAdminOverviewLive, getAdminOverviewSummary } from '../api'
import type { AdminOverviewRange } from '../types'

export const ADMIN_OVERVIEW_LIVE_INTERVAL_MS = 3000
export const ADMIN_OVERVIEW_SUMMARY_INTERVAL_MS = 30_000

export function useAdminOverviewLive() {
  return useQuery({
    queryKey: ['admin-overview', 'live'],
    queryFn: getAdminOverviewLive,
    refetchInterval: ADMIN_OVERVIEW_LIVE_INTERVAL_MS,
    staleTime: ADMIN_OVERVIEW_LIVE_INTERVAL_MS,
    placeholderData: keepPreviousData,
    meta: { errorToast: false },
  })
}

export function useAdminOverviewSummary(range: AdminOverviewRange) {
  return useQuery({
    queryKey: ['admin-overview', 'summary', range],
    queryFn: () => getAdminOverviewSummary(range),
    refetchInterval: ADMIN_OVERVIEW_SUMMARY_INTERVAL_MS,
    staleTime: ADMIN_OVERVIEW_SUMMARY_INTERVAL_MS,
    placeholderData: keepPreviousData,
    meta: { errorToast: false },
  })
}
