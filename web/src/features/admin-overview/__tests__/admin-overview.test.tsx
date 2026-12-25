import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ThemeProvider } from '@/context/theme-provider'
import { api } from '@/lib/api'
import { DEFAULT_CURRENCY_CONFIG, useSystemConfigStore } from '@/stores/system-config-store'

import {
  ADMIN_OVERVIEW_LIVE_INTERVAL_MS,
  ADMIN_OVERVIEW_SUMMARY_INTERVAL_MS,
} from '../hooks/use-admin-overview'
import { AdminOverview } from '..'
import type {
  AdminOverviewLiveResponse,
  AdminOverviewSummaryResponse,
} from '../types'

const liveResponse: AdminOverviewLiveResponse = {
  updated_at: 1_797_000_000,
  today: {
    new_users: 143,
    new_users_delta_pct: 6.7,
    input_tokens: 292_000_000,
    output_tokens: 96_000_000,
    total_tokens: 388_000_000,
    tokens_delta_pct: 5.4,
    revenue_usd: 21760,
    revenue_delta_pct: 9.9,
    consumed_usd: 14030,
    profit_usd: 7730,
    profit_delta_pct: 17.1,
    profit_margin_pct: 35.5,
    orders: 12,
  },
}

const summary7d: AdminOverviewSummaryResponse = {
  range: '7d',
  updated_at: 1_797_000_000,
  totals: {
    users_total: 12486,
    users_delta_pct: 8.2,
    tokens: {
      input: 1_760_000_000,
      output: 650_000_000,
      total: 2_410_000_000,
      delta_pct: 18.6,
    },
    revenue_usd: 128460,
    revenue_delta_pct: 12.4,
    consumed_usd: 86230,
    profit_usd: 42230,
    profit_delta_pct: 16.9,
    profit_margin_pct: 32.9,
    orders: 386,
  },
  trend: {
    dates: [
      '2026-12-11',
      '2026-12-12',
      '2026-12-13',
      '2026-12-14',
      '2026-12-15',
      '2026-12-16',
      '2026-12-17',
    ],
    money: {
      revenue_usd: [14200, 16800, 15600, 18900, 21400, 19800, 21760],
      consumed_usd: [9800, 11200, 10600, 12800, 14600, 13200, 14030],
    },
    token: {
      input: [205, 230, 222, 258, 285, 268, 292],
      output: [78, 88, 84, 98, 106, 100, 96],
    },
    user: { new_users: [86, 112, 98, 134, 121, 156, 143] },
  },
  top_models: [
    {
      model: 'gpt-5.2',
      is_other: false,
      tokens: 1_020_000_000,
      cost_usd: 34200,
      share_pct: 42.3,
    },
    {
      model: '',
      is_other: true,
      tokens: 124_000_000,
      cost_usd: 3120,
      share_pct: 5.2,
    },
  ],
  new_users_7d: {
    dates: [
      '2026-12-11',
      '2026-12-12',
      '2026-12-13',
      '2026-12-14',
      '2026-12-15',
      '2026-12-16',
      '2026-12-17',
    ],
    values: [86, 112, 98, 134, 121, 156, 143],
  },
  channel_health: [
    {
      id: 1,
      name: 'OpenAI primary',
      calls: 148203,
      success_rate: 99.6,
      status: 'good',
    },
    {
      id: 4,
      name: 'Backup pool',
      calls: 18204,
      success_rate: 97.4,
      status: 'warn',
    },
  ],
}

const summary30d: AdminOverviewSummaryResponse = {
  ...summary7d,
  range: '30d',
  totals: {
    ...summary7d.totals,
    users_total: 12990,
    revenue_usd: 486200,
    profit_usd: 157300,
    orders: 1542,
  },
  trend: {
    ...summary7d.trend,
    dates: Array.from(
      { length: 30 },
      (_, index) => `2026-11-${String(18 + index).padStart(2, '0')}`
    ),
  },
}

let queryClient: QueryClient

function renderOverview() {
  queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  return render(
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <AdminOverview />
      </QueryClientProvider>
    </ThemeProvider>
  )
}

function installApiMock(onRequest?: (url: string, range?: string) => void) {
  return vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    const range = (
      config as { params?: { range?: string } } | undefined
    )?.params?.range
    onRequest?.(url, range)
    if (url === '/api/admin-overview/live') {
      return { data: { success: true, data: liveResponse } }
    }
    if (url === '/api/admin-overview/summary') {
      return {
        data: {
          success: true,
          data: range === '30d' ? summary30d : summary7d,
        },
      }
    }
    throw new Error(`unexpected url ${url}`)
  })
}

beforeEach(() => {
  useSystemConfigStore.setState({
    config: {
      systemName: '源一',
      logo: '',
      currency: { ...DEFAULT_CURRENCY_CONFIG },
    },
  })
})

afterEach(() => {
  cleanup()
  queryClient?.clear()
  vi.restoreAllMocks()
})

describe('AdminOverview page', () => {
  it('renders today metrics, totals, trend, models and channels', async () => {
    installApiMock()
    renderOverview()

    expect(
      await screen.findByRole('heading', { name: 'Data Overview' })
    ).toBeInTheDocument()
    expect(await screen.findByText('12,486')).toBeInTheDocument()
    expect(screen.getByText('New users today')).toBeInTheDocument()
    expect(screen.getAllByText('$21,760').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('$128,460').length).toBeGreaterThanOrEqual(1)
    expect(screen.getAllByText('2.4B').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('gpt-5.2')).toBeInTheDocument()
    expect(screen.getByText('Other')).toBeInTheDocument()
    expect(screen.getByText('OpenAI primary')).toBeInTheDocument()
    expect(screen.getByText('Normal')).toBeInTheDocument()
    expect(screen.getByText('Low')).toBeInTheDocument()
  })

  it('switches trend metrics and requests a 30 day summary when range changes', async () => {
    const requests: Array<{ url: string; range?: string }> = []
    installApiMock((url, range) => requests.push({ url, range }))
    const user = userEvent.setup()
    renderOverview()
    await screen.findByText('12,486')

    await user.click(screen.getByRole('button', { name: 'Token' }))
    expect(screen.getByText('Input Token')).toBeInTheDocument()
    expect(screen.getByText('Output Token')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Last 30 days' }))
    await waitFor(() => {
      expect(requests).toContainEqual({
        url: '/api/admin-overview/summary',
        range: '30d',
      })
    })
    expect(await screen.findByText('$486,200')).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Last 30 days' })
    ).toHaveAttribute('aria-pressed', 'true')
  })

  it('shows an error state and retries loading when requested', async () => {
    const getSpy = vi
      .spyOn(api, 'get')
      .mockRejectedValueOnce(new Error('network down'))
      .mockRejectedValueOnce(new Error('network down'))
    renderOverview()

    expect(
      await screen.findByText('Failed to load data overview')
    ).toBeInTheDocument()

    getSpy.mockRestore()
    installApiMock()
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('12,486')).toBeInTheDocument()
  })

  it('polls live data every 3 seconds and summaries every 30 seconds', () => {
    expect(ADMIN_OVERVIEW_LIVE_INTERVAL_MS).toBe(3000)
    expect(ADMIN_OVERVIEW_SUMMARY_INTERVAL_MS).toBe(30_000)
  })
})
