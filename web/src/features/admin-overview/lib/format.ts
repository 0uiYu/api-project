import { formatBillingCurrencyFromUSD } from '@/lib/currency'
import { formatCompactNumber, formatNumber } from '@/lib/format'

export function formatOverviewCount(
  value: number,
  locale: Intl.LocalesArgument | undefined
): string {
  if (!Number.isFinite(value)) return '-'
  return formatNumber(value, locale)
}

export function formatOverviewTokens(
  value: number,
  locale: Intl.LocalesArgument | undefined
): string {
  if (!Number.isFinite(value)) return '-'
  if (Math.abs(value) >= 1_000) {
    return formatCompactNumber(value, locale)
  }
  return formatNumber(value, locale)
}

export function formatOverviewCurrency(
  valueUSD: number,
  locale: Intl.LocalesArgument | undefined
): string {
  if (!Number.isFinite(valueUSD)) return '-'
  return formatBillingCurrencyFromUSD(valueUSD, {
    digitsLarge: 2,
    digitsSmall: 2,
    locale,
  })
}

export function formatOverviewPercent(
  value: number,
  locale: Intl.LocalesArgument | undefined
): string {
  if (!Number.isFinite(value)) return '0%'
  return `${formatNumber(Math.abs(value), locale)}%`
}

export function formatOverviewDateLabel(isoDate: string): string {
  const parts = isoDate.split('-')
  if (parts.length !== 3) return isoDate
  const month = Number(parts[1])
  const day = Number(parts[2])
  if (!Number.isFinite(month) || !Number.isFinite(day)) return isoDate
  return `${month}/${day}`
}

export function formatOverviewCurrencyCompact(
  valueUSD: number,
  locale: Intl.LocalesArgument | undefined
): string {
  if (!Number.isFinite(valueUSD)) return '-'
  return formatBillingCurrencyFromUSD(valueUSD, { compact: true, locale })
}
