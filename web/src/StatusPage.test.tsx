import { describe, expect, it } from 'vitest'
import { render, screen } from '@testing-library/react'
import { StatusPage } from './StatusPage'
import type { DayBucket, ProjectInfo, RunInfo, Snapshot, SyncRow, WindowStats } from './types'

const now = new Date('2026-12-07T12:00:00Z')

function stats(overrides: Partial<WindowStats> = {}): WindowStats {
  return {
    total: 100,
    success: 99,
    failure: 1,
    other: 0,
    success_rate: 0.99,
    p50_s: 65,
    p95_s: 240,
    ...overrides,
  }
}

function daily(): DayBucket[] {
  const buckets: DayBucket[] = []
  for (let i = 0; i < 30; i++) {
    const date = new Date(Date.UTC(2026, 10, 8 + i)).toISOString().slice(0, 10)
    buckets.push({
      date,
      total: i === 29 ? 0 : 10,
      success: i === 29 ? 0 : 9,
      failure: i === 29 ? 0 : 1,
      other: 0,
      success_rate: i === 29 ? null : 0.9,
    })
  }
  return buckets
}

const project: ProjectInfo = {
  id: 1,
  org: 'nsgo-dev',
  full_name: 'nsgo-dev/nsgo',
  enabled: true,
  archived: false,
  stats_24h: stats(),
  stats_30d: stats({ total: 223 }),
  daily: daily(),
  last_run: {
    run_id: 9,
    project: 'nsgo-dev/nsgo',
    workflow: 'Test',
    event: 'push',
    branch: 'main',
    status: 'completed',
    conclusion: 'success',
    created_at: '2026-12-07T11:55:00Z',
    duration_s: 65,
    html_url: 'https://example.invalid/9',
  },
  last_sync: {
    at: '2026-12-07T11:59:00Z',
    status: 'done',
    pages: 2,
    requests: 3,
    duration_ms: 450,
    age_seconds: 60,
  },
}

const run: RunInfo = project.last_run as RunInfo

const sync: SyncRow = {
  id: 5,
  project: 'nsgo-dev/nsgo',
  kind: 'runs',
  at: '2026-12-07T11:59:00Z',
  finished_at: '2026-12-07T11:59:01Z',
  status: 'budget_exceeded',
  pages: 3,
  requests: 4,
  runs_seen: 300,
  runs_inserted: 250,
  runs_updated: 50,
  duration_ms: 812,
  error: '',
  age_seconds: 60,
}

function snapshot(overrides: Partial<Snapshot> = {}): Snapshot {
  return {
    status: {
      overall: 'operational',
      generated_at: now.toISOString(),
      totals_24h: stats(),
      totals_30d: stats({ total: 223 }),
      ingestion_healthy: true,
      last_sync: {
        at: '2026-12-07T11:59:00Z',
        status: 'done',
        pages: 2,
        requests: 3,
        duration_ms: 450,
        age_seconds: 60,
      },
    },
    projects: [project],
    runs: [run],
    syncs: [sync],
    fetchedAt: now,
    ...overrides,
  }
}

describe('StatusPage', () => {
  it('renders the banner, project stats, runs, and ingestion rows', () => {
    const { container } = render(<StatusPage snapshot={snapshot()} now={now} />)

    expect(screen.getByRole('heading', { name: 'CI Status' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'All systems operational' })).toBeInTheDocument()
    expect(screen.getAllByText('nsgo-dev/nsgo').length).toBeGreaterThan(0)
    expect(screen.getAllByText('223').length).toBeGreaterThan(0)
    expect(screen.getByText('Test')).toBeInTheDocument()
    expect(screen.getAllByText('Budget reached').length).toBeGreaterThan(0)
    expect(screen.getByText('Daily data')).toBeInTheDocument()
    expect(container.querySelectorAll('.bar')).toHaveLength(30)
    expect(screen.getByText('Ingestion health')).toBeInTheDocument()
  })

  it('warns when ingestion is delayed', () => {
    const delayed = snapshot({
      status: {
        ...snapshot().status,
        ingestion_healthy: false,
        last_sync: {
          at: '2026-12-07T11:00:00Z',
          status: 'failed',
          pages: 1,
          requests: 2,
          duration_ms: 300,
          error: 'github api: status 403: rate limited',
          age_seconds: 3600,
        },
      },
    })
    render(<StatusPage snapshot={delayed} now={now} />)
    expect(screen.getByText('Ingestion is delayed')).toBeInTheDocument()
    expect(screen.getByText('github api: status 403: rate limited')).toBeInTheDocument()
  })

  it('shows unknown overall state when no runs are ingested', () => {
    const empty = snapshot({
      status: {
        ...snapshot().status,
        overall: 'unknown',
        totals_24h: stats({ total: 0, success: 0, failure: 0, success_rate: null, p50_s: null, p95_s: null }),
        ingestion_healthy: false,
        last_sync: null,
      },
      projects: [],
      runs: [],
      syncs: [],
    })
    render(<StatusPage snapshot={empty} now={now} />)
    expect(screen.getByRole('heading', { name: 'Awaiting data' })).toBeInTheDocument()
    expect(screen.getByText('No projects discovered yet.')).toBeInTheDocument()
    expect(screen.getByText('No runs have been ingested yet.')).toBeInTheDocument()
    expect(screen.getByText('No sync attempts recorded yet.')).toBeInTheDocument()
  })
})
