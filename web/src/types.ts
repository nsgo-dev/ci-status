export interface WindowStats {
  total: number
  success: number
  failure: number
  other: number
  success_rate: number | null
  p50_s: number | null
  p95_s: number | null
}

export interface DayBucket {
  date: string
  total: number
  success: number
  failure: number
  other: number
  success_rate: number | null
}

export interface SyncInfo {
  at: string
  status: string
  pages: number
  requests: number
  duration_ms: number
  error?: string
  age_seconds: number
}

export interface RunInfo {
  run_id: number
  project: string
  workflow: string
  event: string
  branch: string
  status: string
  conclusion: string
  created_at: string
  duration_s: number
  html_url: string
}

export interface ProjectInfo {
  id: number
  org: string
  full_name: string
  enabled: boolean
  archived: boolean
  stats_24h: WindowStats
  stats_30d: WindowStats
  daily: DayBucket[]
  last_run: RunInfo | null
  last_sync: SyncInfo | null
}

export type Overall = 'operational' | 'degraded' | 'outage' | 'unknown'

export interface StatusResponse {
  overall: Overall
  generated_at: string
  totals_24h: WindowStats
  totals_30d: WindowStats
  ingestion_healthy: boolean
  last_sync: SyncInfo | null
}

export interface ProjectsResponse {
  projects: ProjectInfo[]
  generated_at: string
}

export interface RunsResponse {
  runs: RunInfo[]
}

export interface SyncRow extends SyncInfo {
  id: number
  project: string
  kind: string
  finished_at: string | null
  runs_seen: number
  runs_inserted: number
  runs_updated: number
}

export interface SyncsResponse {
  syncs: SyncRow[]
}

export interface Snapshot {
  status: StatusResponse
  projects: ProjectInfo[]
  runs: RunInfo[]
  syncs: SyncRow[]
  fetchedAt: Date
}
