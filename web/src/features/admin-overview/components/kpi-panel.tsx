import { Cpu, CreditCard, TrendingUp, Users } from 'lucide-react'
import type { CSSProperties, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'
import { cn } from '@/lib/utils'

import { useAnimatedNumber } from '../hooks/use-animated-number'
import {
  formatOverviewCount,
  formatOverviewCurrency,
  formatOverviewPercent,
  formatOverviewTokens,
} from '../lib/format'
import type {
  AdminOverviewSummaryResponse,
  AdminOverviewToday,
} from '../types'

interface AnimatedValueProps {
  value: number
  format: (value: number) => string
  unit?: string
}

function AnimatedValue(props: AnimatedValueProps) {
  const animated = useAnimatedNumber(props.value)
  return (
    <>
      {props.format(animated)}
      {props.unit != null && <span className='ao-kpi-unit'>{props.unit}</span>}
    </>
  )
}

interface DeltaChipProps {
  value: number
  locale: Intl.LocalesArgument | undefined
  title?: string
}

function DeltaChip(props: DeltaChipProps) {
  const up = props.value >= 0
  return (
    <span
      className={cn('ao-delta', up ? 'up' : 'down')}
      title={props.title}
    >
      <svg
        width='10'
        height='10'
        viewBox='0 0 12 12'
        fill='none'
        aria-hidden='true'
      >
        <path
          d={up ? 'M6 2.2 10 7.4H2L6 2.2Z' : 'M6 9.8 2 4.6H10L6 9.8Z'}
          fill='currentColor'
        />
      </svg>
      {formatOverviewPercent(props.value, props.locale)}
    </span>
  )
}

interface KpiCellProps {
  color: string
  label: string
  icon: ReactNode
  value: number
  format: (value: number) => string
  unit?: string
  delta: number
  deltaTitle?: string
  locale: Intl.LocalesArgument | undefined
  sub: string
  spark?: string
}

function KpiCell(props: KpiCellProps) {
  return (
    <div
      className='ao-kpi-cell'
      style={{ '--ao-kpi-color': props.color } as CSSProperties}
    >
      <div className='ao-kpi-top'>
        <span className='ao-kpi-label'>
          <span className='ao-kpi-kicker' />
          {props.label}
        </span>
        <span className='ao-kpi-icon' aria-hidden='true'>
          {props.icon}
        </span>
      </div>
      <div className='ao-kpi-value'>
        <AnimatedValue
          value={props.value}
          format={props.format}
          unit={props.unit}
        />
      </div>
      <div className='ao-kpi-foot'>
        <div className='ao-kpi-meta'>
          <DeltaChip
            value={props.delta}
            locale={props.locale}
            title={props.deltaTitle}
          />
          <span className='ao-kpi-sub'>{props.sub}</span>
        </div>
        {props.spark != null && (
          <svg
            className='ao-spark'
            viewBox='0 0 70 22'
            aria-hidden='true'
          >
            <path d={props.spark} />
          </svg>
        )}
      </div>
    </div>
  )
}

const ICON_SIZE = 15

interface KpiPanelProps {
  live: AdminOverviewToday
  summary: AdminOverviewSummaryResponse
}

export function KpiPanel(props: KpiPanelProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const today = props.live
  const totals = props.summary.totals
  const rangeDays = props.summary.trend.dates.length
  const newInRange = props.summary.trend.user.new_users.reduce(
    (sum, value) => sum + value,
    0
  )
  const deltaTitle = t('Compared with previous period')

  const todayCells: KpiCellProps[] = [
    {
      color: '#38bdf8',
      label: t('New users today'),
      icon: <Users size={ICON_SIZE} />,
      value: today.new_users,
      format: (value) => formatOverviewCount(value, locale),
      delta: today.new_users_delta_pct,
      deltaTitle: t('Compared with yesterday'),
      locale,
      sub: t('Compared with yesterday'),
    },
    {
      color: '#9b87ff',
      label: t('Tokens today'),
      icon: <Cpu size={ICON_SIZE} />,
      value: today.total_tokens,
      format: (value) => formatOverviewTokens(value, locale),
      unit: 'tokens',
      delta: today.tokens_delta_pct,
      deltaTitle: t('Compared with yesterday'),
      locale,
      sub: `${t('Input')} ${formatOverviewTokens(today.input_tokens, locale)} · ${t('Output')} ${formatOverviewTokens(today.output_tokens, locale)}`,
    },
    {
      color: '#34d6a3',
      label: t('Top-up today'),
      icon: <CreditCard size={ICON_SIZE} />,
      value: today.revenue_usd,
      format: (value) => formatOverviewCurrency(value, locale),
      delta: today.revenue_delta_pct,
      deltaTitle: t('Compared with yesterday'),
      locale,
      sub: `${formatOverviewCount(today.orders, locale)} ${t('top-up orders')}`,
    },
    {
      color: '#f5b83d',
      label: t('Net profit today'),
      icon: <TrendingUp size={ICON_SIZE} />,
      value: today.profit_usd,
      format: (value) => formatOverviewCurrency(value, locale),
      delta: today.profit_delta_pct,
      deltaTitle: t('Compared with yesterday'),
      locale,
      sub: `${t('Margin')} ${formatOverviewPercent(today.profit_margin_pct, locale)}`,
    },
  ]

  const totalCells: KpiCellProps[] = [
    {
      color: '#38bdf8',
      label: t('Total users'),
      icon: <Users size={ICON_SIZE} />,
      value: totals.users_total,
      format: (value) => formatOverviewCount(value, locale),
      delta: totals.users_delta_pct,
      deltaTitle,
      locale,
      sub: `${t('New in period')} ${formatOverviewCount(newInRange, locale)}`,
      spark: 'M2 17 L11 15 L21 13 L31 14 L41 10 L51 8 L60 6 L68 4',
    },
    {
      color: '#9b87ff',
      label: t('Token usage'),
      icon: <Cpu size={ICON_SIZE} />,
      value: totals.tokens.total,
      format: (value) => formatOverviewTokens(value, locale),
      unit: 'tokens',
      delta: totals.tokens.delta_pct,
      deltaTitle,
      locale,
      sub: `${t('Input')} ${formatOverviewTokens(totals.tokens.input, locale)} · ${t('Output')} ${formatOverviewTokens(totals.tokens.output, locale)}`,
      spark: 'M2 18 L11 16 L21 17 L31 12 L41 9 L51 11 L60 6 L68 5',
    },
    {
      color: '#34d6a3',
      label: t('Top-up revenue'),
      icon: <CreditCard size={ICON_SIZE} />,
      value: totals.revenue_usd,
      format: (value) => formatOverviewCurrency(value, locale),
      delta: totals.revenue_delta_pct,
      deltaTitle,
      locale,
      sub: `${formatOverviewCount(totals.orders, locale)} ${t('top-up orders')}`,
      spark: 'M2 17 L11 15 L21 16 L31 11 L41 8 L51 10 L60 5 L68 4',
    },
    {
      color: '#f5b83d',
      label: t('Net profit'),
      icon: <TrendingUp size={ICON_SIZE} />,
      value: totals.profit_usd,
      format: (value) => formatOverviewCurrency(value, locale),
      delta: totals.profit_delta_pct,
      deltaTitle,
      locale,
      sub: `${t('Margin')} ${formatOverviewPercent(totals.profit_margin_pct, locale)}`,
      spark: 'M2 18 L11 16 L21 14 L31 15 L41 11 L51 9 L60 7 L68 4',
    },
  ]

  return (
    <section
      className='ao-panel ao-kpi-panel'
      aria-label={t('Key business metrics')}
    >
      <div className='ao-scan' aria-hidden='true' />
      <div className='ao-kpi-row ao-today' aria-label={t('Today')}>
        {todayCells.map((cell) => (
          <KpiCell key={cell.label} {...cell} />
        ))}
      </div>
      <div
        className='ao-kpi-row ao-totals'
        aria-label={
          rangeDays === 30 ? t('Last 30 days') : t('Last 7 days')
        }
      >
        {totalCells.map((cell) => (
          <KpiCell key={cell.label} {...cell} />
        ))}
      </div>
    </section>
  )
}
