import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import App from './App'

const now = '2026-12-07T12:00:00Z'

const responses: Record<string, unknown> = {
  '/api/status': {
    overall: 'operational',
    generated_at: now,
    totals_24h: { total: 10, success: 10, failure: 0, other: 0, success_rate: 1, p50_s: 30, p95_s: 60 },
    totals_30d: { total: 300, success: 297, failure: 3, other: 0, success_rate: 0.99, p50_s: 30, p95_s: 90 },
    ingestion_healthy: true,
    last_sync: { at: now, status: 'done', pages: 1, requests: 1, duration_ms: 100, age_seconds: 0 },
  },
  '/api/projects': {
    projects: [],
    generated_at: now,
  },
  '/api/runs': { runs: [] },
  '/api/syncs': { syncs: [] },
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('App', () => {
  it('loads the API and renders the status page', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input)
        const body = responses[url.split('?')[0]]
        if (!body) {
          return { ok: false, status: 404, json: async () => ({}) } as Response
        }
        return { ok: true, status: 200, json: async () => body } as Response
      }),
    )

    render(<App />)
    expect(await screen.findByRole('heading', { name: 'CI Status' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'All systems operational' })).toBeInTheDocument()
    expect(fetch).toHaveBeenCalledTimes(4)
  })
})
