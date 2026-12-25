import {
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type PointerEvent as ReactPointerEvent,
} from 'react'
import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'

import { buildChartScale, smoothAreaPath, smoothLinePath } from '../lib/chart'
import {
  formatOverviewCount,
  formatOverviewCurrency,
  formatOverviewCurrencyCompact,
  formatOverviewDateLabel,
  formatOverviewTokens,
} from '../lib/format'
import type {
  AdminOverviewSummaryResponse,
  AdminOverviewTrendTab,
} from '../types'

interface TrendChartProps {
  data: AdminOverviewSummaryResponse
}

interface TrendSeries {
  key: string
  cls: 's0' | 's1'
  color: string
  name: string
  values: number[]
  format: (value: number) => string
}

const CHART_MARGIN = { top: 14, right: 16, bottom: 26, left: 60 }

function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

function formatClock(unixSeconds: number): string {
  const date = new Date(unixSeconds * 1000)
  return `${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max)
}

export function TrendChart(props: TrendChartProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const [tab, setTab] = useState<AdminOverviewTrendTab>('money')
  const [size, setSize] = useState({ width: 800, height: 360 })
  const [hoverIndex, setHoverIndex] = useState<number | null>(null)
  const wrapRef = useRef<HTMLDivElement | null>(null)
  const gradientBase = useId().replaceAll(':', '')

  useLayoutEffect(() => {
    const element = wrapRef.current
    if (!element) return
    const update = () => {
      const rect = element.getBoundingClientRect()
      if (rect.width <= 0 || rect.height <= 0) return
      setSize((previous) => {
        const next = {
          width: Math.round(rect.width),
          height: Math.round(rect.height),
        }
        if (
          previous.width === next.width &&
          previous.height === next.height
        ) {
          return previous
        }
        return next
      })
    }
    update()
    if (typeof ResizeObserver !== 'undefined') {
      const observer = new ResizeObserver(update)
      observer.observe(element)
      return () => observer.disconnect()
    }
    window.addEventListener('resize', update)
    return () => window.removeEventListener('resize', update)
  }, [])

  const labels = props.data.trend.dates
  const rangeDays = labels.length

  const series = useMemo<TrendSeries[]>(() => {
    if (tab === 'money') {
      return [
        {
          key: 'revenue',
          cls: 's0',
          color: 'var(--ao-series-0)',
          name: t('Top-up revenue'),
          values: props.data.trend.money.revenue_usd,
          format: (value) => formatOverviewCurrency(value, locale),
        },
        {
          key: 'consumed',
          cls: 's1',
          color: 'var(--ao-series-1)',
          name: t('Quota consumption'),
          values: props.data.trend.money.consumed_usd,
          format: (value) => formatOverviewCurrency(value, locale),
        },
      ]
    }
    if (tab === 'token') {
      return [
        {
          key: 'input',
          cls: 's0',
          color: 'var(--ao-series-0)',
          name: t('Input Token'),
          values: props.data.trend.token.input,
          format: (value) => formatOverviewTokens(value, locale),
        },
        {
          key: 'output',
          cls: 's1',
          color: 'var(--ao-series-1)',
          name: t('Output Token'),
          values: props.data.trend.token.output,
          format: (value) => formatOverviewTokens(value, locale),
        },
      ]
    }
    return [
      {
        key: 'new_users',
        cls: 's0',
        color: 'var(--ao-series-0)',
        name: t('New users'),
        values: props.data.trend.user.new_users,
        format: (value) => formatOverviewCount(value, locale),
      },
    ]
  }, [props.data, tab, t, locale])

  const rangeLabel = rangeDays === 30 ? t('Last 30 days') : t('Last 7 days')
  let tabSubtitle = t('Daily new users')
  if (tab === 'money') {
    tabSubtitle = t('Daily top-up revenue and quota consumption')
  } else if (tab === 'token') {
    tabSubtitle = t('Daily input and output tokens')
  }

  const axisFormat = (value: number): string => {
    if (tab === 'money') {
      if (value >= 1000) return formatOverviewCurrencyCompact(value, locale)
      return formatOverviewCurrency(value, locale)
    }
    if (tab === 'token') return formatOverviewTokens(value, locale)
    return formatOverviewCount(value, locale)
  }

  const width = size.width
  const height = size.height
  const margin = {
    ...CHART_MARGIN,
    left: width < 520 ? 48 : CHART_MARGIN.left,
  }
  const innerW = Math.max(1, width - margin.left - margin.right)
  const innerH = Math.max(1, height - margin.top - margin.bottom)
  const maxValue = Math.max(
    ...series.flatMap((item) => item.values),
    0
  )
  const scale = buildChartScale(maxValue * 1.06)
  const xAt = (index: number) =>
    margin.left + (innerW * index) / Math.max(1, labels.length - 1)
  const yAt = (value: number) =>
    margin.top + innerH - (innerH * value) / scale.max
  const baselineY = margin.top + innerH

  const pointsBySeries = series.map((item) =>
    item.values.map((value, index) => ({
      x: xAt(index),
      y: yAt(value),
    }))
  )

  const primaryAverage =
    series[0].values.length > 0
      ? series[0].values.reduce((sum, value) => sum + value, 0) /
        series[0].values.length
      : 0
  const averageY = yAt(primaryAverage)

  let labelStep = 5
  if (rangeDays <= 7) labelStep = 1
  else if (width < 560) labelStep = 7
  const chartSignature = `${tab}-${labels[0] ?? ''}-${rangeDays}-${series
    .map((item) => item.values.join(','))
    .join('|')}`

  const hoverLabel = hoverIndex != null ? labels[hoverIndex] : null
  const hoverPrimaryY =
    hoverIndex != null ? pointsBySeries[0][hoverIndex]?.y ?? margin.top : 0
  const hoverX = hoverIndex != null ? xAt(hoverIndex) : 0
  const readout =
    hoverIndex != null && hoverLabel != null
      ? `X ${formatOverviewDateLabel(hoverLabel)}  ·  Y ${series
          .map((item) => item.format(item.values[hoverIndex] ?? 0))
          .join(' / ')}`
      : 'X -- · Y --'

  const tooltipWidth = 180
  const tooltipLeft =
    hoverIndex != null
      ? clamp(
          hoverX + 16 + tooltipWidth / 2 > width
            ? hoverX - 16 - tooltipWidth / 2
            : hoverX + 16 + tooltipWidth / 2,
          tooltipWidth / 2,
          Math.max(tooltipWidth / 2, width - tooltipWidth / 2)
        )
      : 0

  const handlePointerMove = (
    event: ReactPointerEvent<SVGRectElement>
  ) => {
    const rect = event.currentTarget.getBoundingClientRect()
    if (rect.width <= 0 || labels.length === 0) return
    const x = event.clientX - rect.left
    const ratio = (x - margin.left) / innerW
    const index = clamp(
      Math.round(ratio * (labels.length - 1)),
      0,
      labels.length - 1
    )
    setHoverIndex(index)
  }

  return (
    <div className='ao-panel ao-chart-card'>
      <div className='ao-chart-head'>
        <div>
          <h2 className='ao-block-title'>
            {t('Business Trends')}
            <span className='ao-tech-tag'>Live</span>
          </h2>
          <p className='ao-block-sub'>
            {rangeLabel} · {tabSubtitle}
          </p>
        </div>
        <div
          className='ao-chart-tabs'
          role='group'
          aria-label={t('Trend metric')}
        >
          {(
            [
              ['money', t('Amount')],
              ['token', t('Token')],
              ['user', t('Users')],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type='button'
              data-tab={key}
              aria-pressed={tab === key}
              onClick={() => {
                setTab(key)
                setHoverIndex(null)
              }}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      <div className='ao-series-stats'>
        {series.map((item) => {
          const total = item.values.reduce((sum, value) => sum + value, 0)
          return (
            <div className='ao-series-stat' key={item.key}>
              <span
                className='ao-series-dot'
                style={{ background: item.color }}
              />
              <span className='ao-series-stat-name'>{item.name}</span>
              <span className='ao-series-stat-value'>
                {item.format(total)}
              </span>
            </div>
          )
        })}
      </div>

      <div className='ao-chart-wrap' ref={wrapRef}>
        <svg
          width={width}
          height={height}
          viewBox={`0 0 ${width} ${height}`}
          role='img'
          aria-label={t('Business trends chart')}
        >
          <defs>
            {series.map((item, index) => (
              <linearGradient
                key={item.key}
                id={`${gradientBase}-${index}`}
                x1='0'
                y1='0'
                x2='0'
                y2='1'
              >
                <stop
                  offset='0'
                  className={`ao-area-stop-${index}-start`}
                />
                <stop
                  offset='1'
                  className={`ao-area-stop-${index}-end`}
                />
              </linearGradient>
            ))}
          </defs>

          <g>
            {scale.ticks.map((tick) => {
              const y = yAt(tick)
              return (
                <g key={tick}>
                  <line
                    className='ao-grid-line'
                    x1={margin.left}
                    x2={width - margin.right}
                    y1={y}
                    y2={y}
                  />
                  <text
                    className='ao-axis-text'
                    x={margin.left - 9}
                    y={y + 3.5}
                    textAnchor='end'
                  >
                    {axisFormat(tick)}
                  </text>
                </g>
              )
            })}
          </g>

          <g key={chartSignature}>
            {series.map((item, index) => {
              const points = pointsBySeries[index]
              return (
                <g key={item.key}>
                  <path
                    className='ao-area-fill'
                    fill={`url(#${gradientBase}-${index})`}
                    d={smoothAreaPath(points, baselineY)}
                  />
                  <path
                    className={`ao-series-line ${item.cls}`}
                    d={smoothLinePath(points)}
                    pathLength={1}
                    style={{ animationDelay: `${index * 0.12}s` }}
                  />
                </g>
              )
            })}

            <line
              className='ao-avg-line'
              x1={margin.left}
              x2={width - margin.right}
              y1={averageY}
              y2={averageY}
            />
            <text
              className='ao-avg-label'
              x={width - margin.right - 2}
              y={averageY - 6}
              textAnchor='end'
            >
              AVG {series[0].format(primaryAverage)}
            </text>

            {labels.length <= 10 &&
              series.map((item, seriesIndex) =>
                pointsBySeries[seriesIndex].map((point) => (
                  <circle
                    key={`${item.key}-${point.x}-${point.y}`}
                    className={`ao-data-node ${item.cls}`}
                    r='2.4'
                    cx={point.x}
                    cy={point.y}
                  />
                ))
              )}

            {series.map((item, seriesIndex) => {
              const points = pointsBySeries[seriesIndex]
              const lastPoint = points.at(-1)
              if (!lastPoint) return null
              return (
                <g key={`latest-${item.key}`}>
                  <circle
                    className={`ao-latest-halo ${item.cls}`}
                    r='6'
                    cx={lastPoint.x}
                    cy={lastPoint.y}
                  />
                  <circle
                    className={`ao-latest-dot ${item.cls}`}
                    r='3.4'
                    cx={lastPoint.x}
                    cy={lastPoint.y}
                  />
                </g>
              )
            })}
          </g>

          <g>
            {labels.map((label, index) => {
              if (
                rangeDays > 7 &&
                index % labelStep !== 0 &&
                index !== labels.length - 1
              ) {
                return null
              }
              return (
                <text
                  key={label}
                  className='ao-axis-text'
                  x={xAt(index)}
                  y={height - 7}
                  textAnchor='middle'
                >
                  {formatOverviewDateLabel(label)}
                </text>
              )
            })}
          </g>

          {hoverIndex != null && (
            <g>
              <line
                className='ao-crosshair'
                x1={hoverX}
                x2={hoverX}
                y1={margin.top}
                y2={baselineY}
              />
              {series.map((item, seriesIndex) => {
                const point = pointsBySeries[seriesIndex][hoverIndex]
                if (!point) return null
                return (
                  <g key={`hover-${item.key}`}>
                    <circle
                      className='ao-hover-dot-ring'
                      r='6'
                      cx={point.x}
                      cy={point.y}
                    />
                    <circle
                      className={`ao-hover-dot ${item.cls}`}
                      r='4'
                      cx={point.x}
                      cy={point.y}
                    />
                  </g>
                )
              })}
            </g>
          )}

          <rect
            x={margin.left}
            y={margin.top}
            width={innerW}
            height={innerH}
            fill='transparent'
            style={{ cursor: 'crosshair' }}
            onPointerMove={handlePointerMove}
            onPointerLeave={() => setHoverIndex(null)}
          />
        </svg>

        <div className='ao-chart-beam' aria-hidden='true' />
        <div className='ao-chart-readout'>{readout}</div>

        {hoverIndex != null && hoverLabel != null && (
          <div
            className='ao-chart-tooltip'
            role='status'
            aria-live='polite'
            style={{
              left: `${tooltipLeft}px`,
              top: `${Math.max(96, hoverPrimaryY)}px`,
              opacity: 1,
            }}
          >
            <div className='ao-tip-date'>
              {formatOverviewDateLabel(hoverLabel)}
            </div>
            {series.map((item) => (
              <div className='ao-tip-row' key={item.key}>
                <span
                  className='ao-tip-sw'
                  style={{ background: item.color }}
                />
                <span>{item.name}</span>
                <span className='ao-tip-value'>
                  {item.format(item.values[hoverIndex] ?? 0)}
                </span>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className='ao-chart-foot'>
        <span>{t('Data source · Billing ledger')}</span>
        <span>
          <span className='ao-dot'>●</span> {t('Synced')}{' '}
          {formatClock(props.data.updated_at)} · {t('Auto refresh')} 3s / 30s
        </span>
      </div>
    </div>
  )
}
