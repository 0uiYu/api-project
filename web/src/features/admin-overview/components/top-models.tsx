import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'

import {
  formatOverviewCurrency,
  formatOverviewTokens,
} from '../lib/format'
import type { AdminOverviewTopModel } from '../types'

interface TopModelsProps {
  items: AdminOverviewTopModel[]
}

export function TopModels(props: TopModelsProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const maxTokens = Math.max(
    ...props.items.map((item) => item.tokens),
    0
  )

  return (
    <div className='ao-panel ao-side-card'>
      <div className='ao-side-head'>
        <h2 className='ao-side-title'>
          <span className='ao-side-index'>01</span>
          {t('Top 5 models by Token usage')}
        </h2>
        <p className='ao-side-sub'>{t('Last 7 days')}</p>
      </div>
      {props.items.length === 0 ? (
        <p className='ao-empty-inline'>{t('No data yet')}</p>
      ) : (
        <ul className='ao-rank-list'>
          {props.items.map((item) => {
            const name = item.is_other
              ? t('Other')
              : item.model || t('Unknown model')
            const widthPercent =
              maxTokens > 0
                ? Math.max(4, Math.round((item.tokens / maxTokens) * 100))
                : 0
            return (
              <li
                className='ao-rank-item'
                key={item.is_other ? '__other__' : item.model}
                title={`${name} · ${formatOverviewTokens(item.tokens, locale)} tokens · ${formatOverviewCurrency(item.cost_usd, locale)} · ${item.share_pct}%`}
              >
                <div className='ao-rank-meta'>
                  <span className='ao-rank-name'>{name}</span>
                  <span className='ao-rank-value'>
                    <b>{formatOverviewTokens(item.tokens, locale)}</b> ·{' '}
                    {formatOverviewCurrency(item.cost_usd, locale)}
                  </span>
                </div>
                <div className='ao-rank-track'>
                  <div
                    className='ao-rank-fill'
                    style={{ width: `${widthPercent}%` }}
                  />
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
