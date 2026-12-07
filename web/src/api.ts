import type { ProjectsResponse, RunsResponse, StatusResponse, SyncsResponse } from './types'

async function getJSON<T>(path: string): Promise<T> {
  const response = await fetch(path, { headers: { accept: 'application/json' } })
  if (!response.ok) {
    throw new Error(`${path} returned ${response.status}`)
  }
  return (await response.json()) as T
}

export function fetchStatus(): Promise<StatusResponse> {
  return getJSON<StatusResponse>('/api/status')
}

export function fetchProjects(): Promise<ProjectsResponse> {
  return getJSON<ProjectsResponse>('/api/projects')
}

export function fetchRuns(limit = 20): Promise<RunsResponse> {
  return getJSON<RunsResponse>(`/api/runs?limit=${limit}`)
}

export function fetchSyncs(limit = 10): Promise<SyncsResponse> {
  return getJSON<SyncsResponse>(`/api/syncs?limit=${limit}`)
}
