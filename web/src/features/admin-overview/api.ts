import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  AdminOverviewLiveResponse,
  AdminOverviewRange,
  AdminOverviewSummaryResponse,
} from './types'

export async function getAdminOverviewLive(): Promise<AdminOverviewLiveResponse> {
  const response = await api.get<{
    success: boolean
    data: AdminOverviewLiveResponse
  }>('/api/admin-overview/live')
  return requireServerSuccess(response.data).data
}

export async function getAdminOverviewSummary(
  range: AdminOverviewRange
): Promise<AdminOverviewSummaryResponse> {
  const response = await api.get<{
    success: boolean
    data: AdminOverviewSummaryResponse
  }>('/api/admin-overview/summary', { params: { range } })
  return requireServerSuccess(response.data).data
}
