import { useTranslation } from 'react-i18next'

import { toIntlLocale } from '@/i18n/languages'

import { formatOverviewCount } from '../lib/format'
import type { AdminOverviewChannelHealth } from '../types'

interface ChannelHealthProps {
  items: AdminOverviewChannelHealth[]
}

export function ChannelHealth(props: ChannelHealthProps) {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)

  return (
    <div className='ao-panel ao-side-card'>
      <div className='ao-side-head'>
        <h2 className='ao-side-title'>
          <span className='ao-side-index'>03</span>
          {t('Channel health')}
        </h2>
        <p className='ao-side-sub'>{t('Success rate (24h)')}</p>
      </div>
      {props.items.length === 0 ? (
        <p className='ao-empty-inline'>{t('No data yet')}</p>
      ) : (
        <ul className='ao-channel-list'>
          {props.items.map((item) => {
            const good = item.status === 'good'
            return (
              <li
                className='ao-channel-row'
                key={item.id}
                title={`${item.name} · ${item.success_rate}% · ${formatOverviewCount(item.calls, locale)}`}
              >
                <span className='ao-channel-name'>{item.name}</span>
                <div className='ao-channel-meter'>
                  <div
                    className='ao-channel-fill'
                    style={{
                      width: `${Math.min(100, Math.max(0, item.success_rate))}%`,
                    }}
                  />
                </div>
                <span className='ao-channel-pct'>
                  {item.success_rate}%
                </span>
                <span className='ao-channel-state'>
                  <span
                    className={`ao-status-chip ${good ? 'good' : 'warn'}`}
                  >
                    <span className='ao-status-dot' />
                    {good ? t('Normal') : t('Low')}
                  </span>
                </span>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
