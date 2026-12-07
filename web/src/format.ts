export type Tone = 'good' | 'warning' | 'critical' | 'neutral'

export function formatDuration(seconds: number | null | undefined): string {
  if (seconds == null || seconds <= 0) {
    return '—'
  }
  if (seconds < 60) {
    return `${Math.round(seconds)}s`
  }
  if (seconds < 3600) {
    const minutes = Math.floor(seconds / 60)
    const rest = Math.round(seconds % 60)
    return rest > 0 ? `${minutes}m ${rest}s` : `${minutes}m`
  }
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.round((seconds % 3600) / 60)
  return minutes > 0 ? `${hours}h ${minutes}m` : `${hours}h`
}

export function formatRate(rate: number | null | undefined): string {
  if (rate == null) {
    return '—'
  }
  if (rate >= 0.9995) {
    return '100%'
  }
  return `${(rate * 100).toFixed(1)}%`
}

const compact = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })

export function formatCount(value: number): string {
  return value < 10000 ? String(value) : compact.format(value)
}

export function relativeTime(iso: string, now: Date = new Date()): string {
  const then = new Date(iso).getTime()
  if (Number.isNaN(then)) {
    return '—'
  }
  const seconds = Math.max(0, Math.floor((now.getTime() - then) / 1000))
  if (seconds < 60) {
    return 'just now'
  }
  if (seconds < 3600) {
    return `${Math.floor(seconds / 60)}m ago`
  }
  if (seconds < 86400) {
    return `${Math.floor(seconds / 3600)}h ago`
  }
  return `${Math.floor(seconds / 86400)}d ago`
}

export function dailyTone(rate: number | null | undefined, total: number): Tone | 'none' {
  if (total <= 0 || rate == null) {
    return 'none'
  }
  if (rate >= 0.99) {
    return 'good'
  }
  if (rate >= 0.95) {
    return 'warning'
  }
  return 'critical'
}

export function projectTone(stats24h: { total: number; success_rate: number | null }): Tone | 'none' {
  return dailyTone(stats24h.success_rate, stats24h.total)
}

const conclusionLabels: Record<string, string> = {
  success: 'Success',
  failure: 'Failure',
  timed_out: 'Timed out',
  startup_failure: 'Startup failure',
  action_required: 'Action required',
  cancelled: 'Cancelled',
  skipped: 'Skipped',
  neutral: 'Neutral',
  stale: 'Stale',
  '': 'In progress',
}

export function conclusionLabel(conclusion: string): string {
  return conclusionLabels[conclusion] ?? conclusion
}

export function conclusionTone(conclusion: string): Tone {
  if (conclusion === 'success') {
    return 'good'
  }
  if (conclusion === 'failure' || conclusion === 'timed_out' || conclusion === 'startup_failure' || conclusion === 'action_required') {
    return 'critical'
  }
  if (conclusion === '') {
    return 'warning'
  }
  return 'neutral'
}

export function syncTone(status: string): Tone {
  switch (status) {
    case 'done':
    case 'not_modified':
      return 'good'
    case 'budget_exceeded':
      return 'warning'
    case 'failed':
      return 'critical'
    default:
      return 'neutral'
  }
}

export function syncLabel(status: string): string {
  switch (status) {
    case 'done':
      return 'Done'
    case 'not_modified':
      return 'Not modified'
    case 'budget_exceeded':
      return 'Budget reached'
    case 'failed':
      return 'Failed'
    case 'skipped':
      return 'Skipped'
    case 'running':
      return 'Running'
    default:
      return status || 'Unknown'
  }
}

export function toneLabel(tone: Tone | 'none'): string {
  switch (tone) {
    case 'good':
      return 'Good'
    case 'warning':
      return 'Degraded'
    case 'critical':
      return 'Failed'
    case 'neutral':
      return 'Unknown'
    default:
      return 'No data'
  }
}

export function formatDay(date: string): string {
  const parsed = new Date(`${date}T00:00:00Z`)
  if (Number.isNaN(parsed.getTime())) {
    return date
  }
  return parsed.toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' })
}

export function formatTimestamp(iso: string): string {
  const parsed = new Date(iso)
  if (Number.isNaN(parsed.getTime())) {
    return '—'
  }
  return parsed.toLocaleString('en-US', {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    timeZone: 'UTC',
    hour12: false,
  })
}
