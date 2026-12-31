import { useId, useState } from 'react'
import {
  Area,
  CartesianGrid,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'

import { formatNumber } from '@/lib/format'

import { type Report, money, values } from './operations-data'
import { inks } from './operations-palette'

const glyphs: Record<string, string> = {
  0: 'M7 0H21L28 7V33L21 40H7L0 33V7Z M10 7L8 9V31L10 33H18L20 31V9L18 7Z',
  1: 'M2 8L14 0H21V33H28V40H2V33H13V10L2 17Z',
  2: 'M0 7L7 0H21L28 7V18L21 25H10L8 27V33H28V40H0V24L6 18H18L20 16V9L18 7H10L8 9V13H0Z',
  3: 'M0 7L7 0H21L28 7V16L24 20L28 24V33L21 40H7L0 33V28H8V31L10 33H18L20 31V25L18 23H9V16H18L20 14V9L18 7H10L8 9V12H0Z',
  4: 'M15 0H24V25H29V32H24V40H16V32H0V24Z M8 25H16V11Z',
  5: 'M1 0H27V7H9V15H22L28 21V33L21 40H7L0 33V28H8V31L10 33H18L20 31V24L18 22H1Z',
  6: 'M7 0H21L28 7V11H20V9L18 7H10L8 9V16H22L28 22V33L21 40H7L0 33V7Z M8 23V31L10 33H18L20 31V25L18 23Z',
  7: 'M0 0H28V8L14 40H5L20 7H0Z',
  8: 'M7 0H21L28 7V16L24 20L28 24V33L21 40H7L0 33V24L4 20L0 16V7Z M10 7L8 9V14L10 16H18L20 14V9L18 7Z M10 23L8 25V31L10 33H18L20 31V25L18 23Z',
  9: 'M7 0H21L28 7V33L21 40H7L0 33V29H8V31L10 33H18L20 31V24H6L0 18V7Z M10 7L8 9V15L10 17H20V9L18 7Z',
  ',': 'M0 32H8V40L3 47H0L2 40H0Z',
}

export function HeadlineNumber({
  value,
  profit,
}: {
  value: string
  profit: boolean
}) {
  const id = useId()
  const match = value.match(/^([^0-9]*)([0-9,]+)(.*)$/)
  if (!match) return <span className='empty'>{value}</span>
  const [, prefix, digits, suffix] = match
  const widths = Array.from(digits, (c) => (c === ',' ? 13 : 33))
  const width = widths.reduce((a, b) => a + b, 0) - 5
  return (
    <>
      <span className='currency'>{prefix}</span>
      <span className='integer'>{digits}</span>
      <svg
        className='display-number'
        style={{ maxWidth: '72%' }}
        aria-hidden='true'
        viewBox={`0 0 ${width} 40`}
      >
        <defs>
          <linearGradient id={id} x2='1' y2='1'>
            <stop stopColor='#005941' />
            <stop offset='1' stopColor='#00a87b' />
          </linearGradient>
        </defs>
        <g fillRule='evenodd' fill={profit ? `url(#${id})` : 'currentColor'}>
          {Array.from(digits, (c, i) => (
            <path
              key={i}
              transform={`translate(${widths
                .slice(0, i)
                .reduce((a, b) => a + b, 0)} 0)`}
              d={glyphs[c]}
            />
          ))}
        </g>
      </svg>
      <span className='fraction'>{suffix}</span>
    </>
  )
}
export function Spark({
  data,
  color,
}: {
  data: (number | null)[]
  color: string
}) {
  const id = useId()
  if (data.length < 2 || data.includes(null)) return null
  const series = data.map((v) => v ?? 0)
  const min = Math.min(...series, 0),
    span = Math.max(...series) - min || 1
  const pts = series
    .map((v, i) =>
      [(i * 240) / (series.length - 1), 76 - ((v - min) * 70) / span].join(',')
    )
    .join(' ')
  return (
    <svg viewBox='0 0 240 80' preserveAspectRatio='none' aria-hidden='true'>
      <defs>
        <linearGradient id={id} x2='0' y2='1'>
          <stop stopColor={color} stopOpacity='.25' />
          <stop offset='1' stopColor={color} stopOpacity='0' />
        </linearGradient>
      </defs>
      <polygon points={`0,80 ${pts} 240,80`} fill={`url(#${id})`} />
      <polyline
        points={pts}
        stroke={color}
        strokeWidth='1.6'
        vectorEffect='non-scaling-stroke'
        fill='none'
      />
    </svg>
  )
}

export function Trend({
  report,
  labels,
  reference,
  zh,
}: {
  report?: Report
  labels: string[]
  reference: boolean
  zh: boolean
}) {
  const [requests, setRequests] = useState(false)
  const [hidden, setHidden] = useState<number[]>([])
  const rows =
    report?.Trend.map((p) => {
      const date = new Date(p.Bucket * 1000 + 28800000).toISOString()
      return {
        label: report.Step === 3600 ? date.slice(11, 16) : date.slice(5, 10),
        ...values(p, report.Unit, reference, report.ErrorsEnabled),
      }
    }) ?? []
  const series = requests ? [4] : [2, 3, 0, 1]
  const id = useId()
  const shown = series.filter((i) => requests || !hidden.includes(i))
  return (
    <article className='wide'>
      <div className='row'>
        <h2>{zh ? '经营趋势' : 'Operations trend'}</h2>
        <div className='tabs' id='moneyTabs'>
          {[zh ? '金额' : 'Revenue', zh ? '请求量' : 'Traffic'].map(
            (text, i) => (
              <button
                type='button'
                key={text}
                className={requests === !!i ? 'on' : ''}
                onClick={() => setRequests(!!i)}
              >
                {text}
              </button>
            )
          )}
        </div>
      </div>
      <div id='legend' className='legend'>
        {series.map((i) => (
          <button
            type='button'
            key={i}
            aria-pressed={shown.includes(i)}
            disabled={requests}
            onClick={() => {
              if (hidden.includes(i)) {
                setHidden(hidden.filter((k) => k !== i))
              } else {
                setHidden(shown.length === 1 ? [] : [...hidden, i])
              }
            }}
          >
            <i style={{ background: inks[i] }} />
            {labels[i]}
          </button>
        ))}
      </div>
      <div id='plot'>
        {rows.length > 0 ? (
          <ResponsiveContainer width='100%' height='100%'>
            <ComposedChart data={rows} margin={{ left: 4, right: 12, top: 12 }}>
              <defs>
                <linearGradient id={id} x2='0' y2='1'>
                  <stop stopColor='var(--mint)' stopOpacity='.22' />
                  <stop offset='1' stopColor='var(--mint)' stopOpacity='0' />
                </linearGradient>
              </defs>
              <CartesianGrid
                vertical={false}
                stroke='var(--edge)'
                strokeDasharray='4 4'
              />
              <XAxis
                dataKey='label'
                tickLine={false}
                axisLine={false}
                minTickGap={22}
                tick={{ fontSize: 11, fill: 'var(--dim)' }}
              />
              <YAxis
                width={72}
                tickLine={false}
                axisLine={false}
                tick={{ fontSize: 11, fill: 'var(--dim)' }}
                tickFormatter={(v) => (requests ? formatNumber(v) : money(v))}
              />
              <Tooltip
                contentStyle={{
                  background: 'var(--card)',
                  borderColor: 'var(--edge)',
                  borderRadius: 8,
                }}
                formatter={(v) =>
                  requests ? formatNumber(Number(v)) : money(Number(v))
                }
              />
              {shown.map((i) => {
                const Curve = i === 0 || requests ? Area : Line
                return (
                  <Curve
                    key={i}
                    type='monotone'
                    dataKey={String(i)}
                    name={labels[i]}
                    stroke={inks[i]}
                    fill={i === 0 || requests ? `url(#${id})` : 'none'}
                    strokeWidth={i === 0 ? 3 : 2}
                    strokeDasharray={i === 1 ? '6 4' : undefined}
                    dot={rows.length === 1}
                    isAnimationActive={false}
                  />
                )
              })}
            </ComposedChart>
          </ResponsiveContainer>
        ) : (
          '—'
        )}
      </div>
    </article>
  )
}
