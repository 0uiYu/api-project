import { beforeEach, describe, expect, it } from 'vitest'

import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { buildChartScale, smoothAreaPath, smoothLinePath } from '../chart'
import {
  formatOverviewCount,
  formatOverviewCurrency,
  formatOverviewDateLabel,
  formatOverviewPercent,
  formatOverviewTokens,
} from '../format'

beforeEach(() => {
  useSystemConfigStore.setState({
    config: {
      systemName: '源一',
      logo: '',
      currency: { ...DEFAULT_CURRENCY_CONFIG },
    },
  })
})

describe('overview formatting helpers', () => {
  it('formats compact token counts and keeps small counts readable', () => {
    expect(formatOverviewTokens(2_410_000_000, 'en')).toBe('2.4B')
    expect(formatOverviewTokens(388_000_000, 'en')).toBe('388M')
    expect(formatOverviewTokens(450, 'en')).toBe('450')
  })

  it('formats currency through the shared currency display settings', () => {
    expect(formatOverviewCurrency(21760, 'en')).toBe('$21,760')
    expect(formatOverviewCurrency(0, 'en')).toBe('$0')
  })

  it('formats number counts, percentages, and date labels', () => {
    expect(formatOverviewCount(12486, 'en')).toBe('12,486')
    expect(formatOverviewPercent(-6.7, 'en')).toBe('6.7%')
    expect(formatOverviewPercent(0, 'en')).toBe('0%')
    expect(formatOverviewDateLabel('2026-12-17')).toBe('12/17')
    expect(formatOverviewDateLabel('bad')).toBe('bad')
  })
})

describe('overview chart helpers', () => {
  it('builds a bounded scale with a tidy max value', () => {
    const scale = buildChartScale(228000)
    expect(scale.max).toBeGreaterThanOrEqual(228000)
    expect(scale.ticks[0]).toBe(0)
    expect(scale.ticks.at(-1)).toBe(scale.max)
    expect(scale.ticks).toHaveLength(6)
    expect(buildChartScale(0)).toEqual({
      step: 1,
      max: 4,
      ticks: [0, 1, 2, 3, 4],
    })
  })

  it('builds smooth line and closed area paths', () => {
    const points = [
      { x: 0, y: 10 },
      { x: 10, y: 4 },
      { x: 20, y: 8 },
    ]
    expect(smoothLinePath(points)).toBe(
      'M 0 10 C 5 10, 5 4, 10 4 C 15 4, 15 8, 20 8'
    )
    const area = smoothAreaPath(points, 20)
    expect(area.startsWith('M 0 10 C 5 10')).toBe(true)
    expect(area.endsWith(' Z')).toBe(true)
    expect(area).toContain('L 20 20 L 0 20')
  })
})
