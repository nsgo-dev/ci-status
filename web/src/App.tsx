import { useEffect, useState } from 'react'
import { fetchProjects, fetchRuns, fetchStatus, fetchSyncs } from './api'
import { StatusPage } from './StatusPage'
import type { Snapshot } from './types'

export default function App() {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false

    const load = async () => {
      try {
        const [status, projects, runs, syncs] = await Promise.all([
          fetchStatus(),
          fetchProjects(),
          fetchRuns(20),
          fetchSyncs(10),
        ])
        if (!cancelled) {
          setSnapshot({
            status,
            projects: projects.projects,
            runs: runs.runs,
            syncs: syncs.syncs,
            fetchedAt: new Date(),
          })
          setError(null)
        }
      } catch (err) {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : 'Failed to load CI status')
        }
      }
    }

    void load()
    const timer = window.setInterval(load, 30_000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [])

  if (!snapshot) {
    return (
      <main className="page">
        <p className="state">{error ? `Unable to load CI status: ${error}` : 'Loading CI status…'}</p>
      </main>
    )
  }

  return <StatusPage snapshot={snapshot} now={snapshot.fetchedAt} staleError={error} />
}
