import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'

import {
  formatOverviewCount,
  formatOverviewDateLabel,
} from '../lib/format'
import type { AdminOverviewNewUsers7d } from '../types'

interface NewUsersBarsProps {
  data: AdminOverviewNewUsers7d
}

export function NewUsersBars(props: NewUsersBarsProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const maxValue = Math.max(...props.data.values, 0)
  const total = props.data.values.reduce((sum, value) => sum + value, 0)
  const peakIndex = props.data.values.indexOf(maxValue)

  return (
    <div className='ao-panel ao-side-card'>
      <div className='ao-side-head'>
        <h2 className='ao-side-title'>
          <span className='ao-side-index'>02</span>
          {t('New users (7 days)')}
        </h2>
        <p className='ao-side-sub'>
          {t('Total')} <b>{formatOverviewCount(total, locale)}</b>
        </p>
      </div>
      {props.data.values.length === 0 ? (
        <p className='ao-empty-inline'>{t('No data yet')}</p>
      ) : (
        <div
          className='ao-col-chart'
          role='img'
          aria-label={t('New users in the last 7 days')}
        >
          {props.data.values.map((value, index) => {
            const date = props.data.dates[index] ?? ''
            const heightPercent =
              maxValue > 0 ? Math.max(3, (value / maxValue) * 100) : 3
            const isPeak = index === peakIndex && maxValue > 0
            return (
              <div
                className='ao-col-item'
                key={date || index}
                title={`${formatOverviewDateLabel(date)} · ${formatOverviewCount(value, locale)}`}
              >
                <div className='ao-col-bar-wrap'>
                  <div
                    className='ao-col-bar'
                    style={{ height: `${heightPercent}%` }}
                  />
                  {isPeak && (
                    <span className='ao-col-peak-label'>
                      {formatOverviewCount(value, locale)}
                    </span>
                  )}
                </div>
                <span className='ao-col-x'>
                  {formatOverviewDateLabel(date)}
                </span>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
