import { Moon, Sun } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { useTheme } from '@/context/theme-provider'
import { useSystemConfig } from '@/hooks/use-system-config'

import './admin-overview.css'

import { ChannelHealth } from './components/channel-health'
import { KpiPanel } from './components/kpi-panel'
import { NewUsersBars } from './components/new-users-bars'
import { ParticleBackground } from './components/particle-background'
import { TopModels } from './components/top-models'
import { TrendChart } from './components/trend-chart'
import {
  useAdminOverviewLive,
  useAdminOverviewSummary,
} from './hooks/use-admin-overview'
import type { AdminOverviewRange } from './types'

function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

function formatClock(date: Date): string {
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}

export function AdminOverview() {
  const { t } = useTranslation()
  const { resolvedTheme, setTheme } = useTheme()
  const { systemName } = useSystemConfig()
  const [range, setRange] = useState<AdminOverviewRange>('7d')
  const [clock, setClock] = useState(() => new Date())

  const liveQuery = useAdminOverviewLive()
  const summaryQuery = useAdminOverviewSummary(range)

  useEffect(() => {
    const timer = window.setInterval(() => setClock(new Date()), 1000)
    return () => window.clearInterval(timer)
  }, [])

  const live = liveQuery.data?.today
  const summary = summaryQuery.data
  const isReady = Boolean(live && summary)
  const hasError =
    (liveQuery.isError && !live) || (summaryQuery.isError && !summary)
  const brandMark = systemName?.trim().charAt(0) || '源'

  const retry = () => {
    void liveQuery.refetch()
    void summaryQuery.refetch()
  }

  const toggleTheme = () => {
    setTheme(resolvedTheme === 'dark' ? 'light' : 'dark')
  }

  return (
    <div className='admin-overview'>
      <ParticleBackground />
      <div className='ao-hud-frame' aria-hidden='true' />
      <div className='ao-layer'>
        <header className='ao-header'>
          <div className='ao-head-title'>
            <span className='ao-brand-mark' aria-hidden='true'>
              {brandMark}
            </span>
            <div className='ao-title-block'>
              <h1 className='ao-title'>{t('Data Overview')}</h1>
              <p className='ao-subtitle'>
                {t('Users, tokens, funds and platform health at a glance')}
              </p>
            </div>
          </div>
          <div className='ao-head-actions'>
            <span className='ao-clock' aria-label={t('Current time')}>
              {formatClock(clock)}
            </span>
            <span className='ao-live-pill'>
              <span className='ao-live-dot' aria-hidden='true' />
              {t('Live data')}
            </span>
            <div
              className='ao-segmented'
              role='group'
              aria-label={t('Time range')}
            >
              <button
                type='button'
                data-range='7d'
                aria-pressed={range === '7d'}
                onClick={() => setRange('7d')}
              >
                {t('Last 7 days')}
              </button>
              <button
                type='button'
                data-range='30d'
                aria-pressed={range === '30d'}
                onClick={() => setRange('30d')}
              >
                {t('Last 30 days')}
              </button>
            </div>
            <button
              type='button'
              className='ao-icon-btn'
              onClick={toggleTheme}
              aria-label={t('Toggle theme')}
              title={t('Toggle theme')}
            >
              {resolvedTheme === 'dark' ? (
                <Sun size={15} aria-hidden='true' />
              ) : (
                <Moon size={15} aria-hidden='true' />
              )}
            </button>
          </div>
        </header>

        {hasError && (
          <div className='ao-state-view'>
            <ErrorState
              title={t('Failed to load data overview')}
              description={t('Please try again later')}
              onRetry={retry}
            />
          </div>
        )}
        {!hasError && (!isReady || !live || !summary) && (
          <div className='ao-state-view'>
            <LoadingState message={t('Loading...')} />
          </div>
        )}
        {!hasError && isReady && live && summary && (
          <>
            <KpiPanel live={live} summary={summary} />
            <div className='ao-main-row'>
              <TrendChart data={summary} />
              <aside className='ao-side-rail' aria-label={t('Details')}>
                <TopModels items={summary.top_models} />
                <NewUsersBars data={summary.new_users_7d} />
                <ChannelHealth items={summary.channel_health} />
              </aside>
            </div>
            <div className='ao-note'>
              <span>{t('Data refreshes automatically')}</span>
              <span>{t('Charts pass color-vision checks')}</span>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
