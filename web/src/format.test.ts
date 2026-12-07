import { describe, expect, it } from 'vitest'
import {
  conclusionLabel,
  conclusionTone,
  dailyTone,
  formatCount,
  formatDuration,
  formatRate,
  projectTone,
  relativeTime,
  syncLabel,
  syncTone,
} from './format'

describe('formatDuration', () => {
  it('formats seconds, minutes, and hours', () => {
    expect(formatDuration(null)).toBe('—')
    expect(formatDuration(0)).toBe('—')
    expect(formatDuration(42)).toBe('42s')
    expect(formatDuration(65)).toBe('1m 5s')
    expect(formatDuration(3600)).toBe('1h')
    expect(formatDuration(3900)).toBe('1h 5m')
  })
})

describe('formatRate', () => {
  it('formats rates and keeps missing data explicit', () => {
    expect(formatRate(null)).toBe('—')
    expect(formatRate(0.99)).toBe('99.0%')
    expect(formatRate(0.9999)).toBe('100%')
    expect(formatRate(0)).toBe('0.0%')
  })
})

describe('formatCount', () => {
  it('compacts large counts', () => {
    expect(formatCount(223)).toBe('223')
    expect(formatCount(40000)).toBe('40K')
  })
})

describe('relativeTime', () => {
  const now = new Date('2026-12-07T12:00:00Z')
  it('uses coarse buckets', () => {
    expect(relativeTime('2026-12-07T11:59:40Z', now)).toBe('just now')
    expect(relativeTime('2026-12-07T11:55:00Z', now)).toBe('5m ago')
    expect(relativeTime('2026-12-07T09:00:00Z', now)).toBe('3h ago')
    expect(relativeTime('2026-12-05T12:00:00Z', now)).toBe('2d ago')
  })
})

describe('tones', () => {
  it('maps pass rates to daily tones', () => {
    expect(dailyTone(0.995, 10)).toBe('good')
    expect(dailyTone(0.97, 10)).toBe('warning')
    expect(dailyTone(0.9, 10)).toBe('critical')
    expect(dailyTone(null, 0)).toBe('none')
    expect(projectTone({ total: 0, success_rate: null })).toBe('none')
  })

  it('maps conclusions and sync statuses', () => {
    expect(conclusionTone('success')).toBe('good')
    expect(conclusionTone('failure')).toBe('critical')
    expect(conclusionTone('cancelled')).toBe('neutral')
    expect(conclusionLabel('timed_out')).toBe('Timed out')
    expect(conclusionLabel('')).toBe('In progress')
    expect(syncTone('done')).toBe('good')
    expect(syncTone('budget_exceeded')).toBe('warning')
    expect(syncTone('failed')).toBe('critical')
    expect(syncLabel('not_modified')).toBe('Not modified')
  })
})
