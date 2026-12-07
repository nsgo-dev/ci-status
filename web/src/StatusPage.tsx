import {
  conclusionLabel,
  conclusionTone,
  dailyTone,
  formatCount,
  formatDay,
  formatDuration,
  formatRate,
  formatTimestamp,
  projectTone,
  relativeTime,
  syncLabel,
  syncTone,
  toneLabel,
} from './format'
import type { Overall, ProjectInfo, RunInfo, Snapshot, SyncRow } from './types'
import type { Tone } from './format'

const overallCopy: Record<Overall, { title: string; description: string }> = {
  operational: { title: 'All systems operational', description: 'CI runs are completing normally.' },
  degraded: { title: 'Partial degradation', description: 'Some CI runs are failing across projects.' },
  outage: { title: 'Major outage', description: 'CI is failing across most projects.' },
  unknown: { title: 'Awaiting data', description: 'No completed runs have been ingested yet.' },
}

const overallTone: Record<Overall, Tone> = {
  operational: 'good',
  degraded: 'warning',
  outage: 'critical',
  unknown: 'neutral',
}

function StatusIcon({ tone, size = 22 }: { tone: Tone; size?: number }) {
  const fill = `var(--status-${tone})`
  if (tone === 'good') {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="12" cy="12" r="10" fill={fill} />
        <path d="M7.5 12.5l3 3 6-7" fill="none" stroke="#ffffff" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
      </svg>
    )
  }
  if (tone === 'warning') {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
        <path d="M12 3l10 18H2z" fill={fill} />
        <path d="M12 9v5" stroke="#0b0b0b" strokeWidth="2" strokeLinecap="round" />
        <circle cx="12" cy="17.5" r="1.2" fill="#0b0b0b" />
      </svg>
    )
  }
  if (tone === 'critical') {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="12" cy="12" r="10" fill={fill} />
        <path d="M8.5 8.5l7 7m0-7l-7 7" stroke="#ffffff" strokeWidth="2" strokeLinecap="round" />
      </svg>
    )
  }
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" aria-hidden="true">
      <circle cx="12" cy="12" r="10" fill={fill} />
      <path d="M9.5 9a2.5 2.5 0 015 0c0 1.5-2.5 2-2.5 3.5" fill="none" stroke="#0b0b0b" strokeWidth="2" strokeLinecap="round" />
      <circle cx="12" cy="16.5" r="1.2" fill="#0b0b0b" />
    </svg>
  )
}

function Legend() {
  const entries: Array<{ tone: Tone | 'none'; label: string }> = [
    { tone: 'good', label: 'Good' },
    { tone: 'warning', label: 'Degraded' },
    { tone: 'critical', label: 'Failed' },
    { tone: 'none', label: 'No data' },
  ]
  return (
    <div className="legend" aria-label="Daily status legend">
      {entries.map((entry) => (
        <span key={entry.label} className={`tone-${entry.tone}`}>
          <span className="swatch" />
          {entry.label}
        </span>
      ))}
    </div>
  )
}

function Pill({ tone, label }: { tone: Tone; label: string }) {
  return (
    <span className={`result tone-${tone}`}>
      <span className="dot" />
      {label}
    </span>
  )
}

function Result({ conclusion }: { conclusion: string }) {
  return <Pill tone={conclusionTone(conclusion)} label={conclusionLabel(conclusion)} />
}

function ProjectCard({ project, now }: { project: ProjectInfo; now: Date }) {
  const tone = projectTone(project.stats_24h)
  const lastRun = project.last_run
  return (
    <article className="card">
      <div className="card-head">
        <div>
          <h3>
            <a href={`https://github.com/${project.full_name}`} target="_blank" rel="noopener noreferrer">
              {project.full_name}
            </a>
          </h3>
          <p className="muted">
            {project.archived ? 'Archived · ' : ''}
            {project.enabled ? '' : 'Disabled · '}
            {lastRun ? `last run ${relativeTime(lastRun.created_at, now)}` : 'no runs yet'}
          </p>
        </div>
        <span className={`chip tone-${tone}`}>
          <span className="dot" />
          {tone === 'none'
            ? project.stats_30d.total > 0
              ? 'No recent runs'
              : 'No data'
            : toneLabel(tone)}
        </span>
      </div>

      <div className="project-stats">
        <div>
          <span>Success · 30d</span>
          <strong>{formatRate(project.stats_30d.success_rate)}</strong>
        </div>
        <div>
          <span>Runs · 30d</span>
          <strong>{formatCount(project.stats_30d.total)}</strong>
        </div>
        <div>
          <span>P50 duration</span>
          <strong>{formatDuration(project.stats_30d.p50_s)}</strong>
        </div>
        <div>
          <span>P95 duration</span>
          <strong>{formatDuration(project.stats_30d.p95_s)}</strong>
        </div>
      </div>

      <div className="bars" role="img" aria-label={`${project.full_name}: daily run status for the last 30 days`}>
        {project.daily.map((day) => {
          const dayTone = dailyTone(day.success_rate, day.total)
          const label =
            day.total === 0
              ? `${formatDay(day.date)}: no runs`
              : `${formatDay(day.date)}: ${day.total} runs, ${day.success} passed, ${day.failure} failed`
          return <span key={day.date} className={`bar tone-${dayTone}`} tabIndex={0} title={label} aria-label={label} />
        })}
      </div>
      <div className="bars-axis">
        <span>{project.daily.length > 0 ? formatDay(project.daily[0].date) : ''}</span>
        <span>{project.daily.length > 0 ? formatDay(project.daily[project.daily.length - 1].date) : ''}</span>
      </div>

      <details className="daily">
        <summary>Daily data</summary>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Day</th>
                <th className="num">Runs</th>
                <th className="num">Passed</th>
                <th className="num">Failed</th>
                <th className="num">Pass rate</th>
              </tr>
            </thead>
            <tbody>
              {project.daily.map((day) => (
                <tr key={day.date}>
                  <td>{formatDay(day.date)}</td>
                  <td className="num">{day.total}</td>
                  <td className="num">{day.success}</td>
                  <td className="num">{day.failure}</td>
                  <td className="num">{formatRate(day.success_rate)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
    </article>
  )
}

function RecentRuns({ runs, now }: { runs: RunInfo[]; now: Date }) {
  if (runs.length === 0) {
    return <p className="state">No runs have been ingested yet.</p>
  }
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th>When</th>
            <th>Project</th>
            <th>Workflow</th>
            <th className="hide-sm">Branch</th>
            <th>Result</th>
            <th className="num">Duration</th>
          </tr>
        </thead>
        <tbody>
          {runs.map((run) => (
            <tr key={`${run.project}-${run.run_id}`}>
              <td className="muted-cell">{relativeTime(run.created_at, now)}</td>
              <td>{run.project}</td>
              <td>
                <a href={run.html_url} target="_blank" rel="noopener noreferrer">
                  {run.workflow || '(unnamed workflow)'}
                </a>
              </td>
              <td className="mono hide-sm">{run.branch || '—'}</td>
              <td>
                <Result conclusion={run.conclusion} />
              </td>
              <td className="num">{formatDuration(run.duration_s)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function IngestionTable({ syncs, now }: { syncs: SyncRow[]; now: Date }) {
  if (syncs.length === 0) {
    return <p className="state">No sync attempts recorded yet.</p>
  }
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            <th>When</th>
            <th>Target</th>
            <th>Kind</th>
            <th>Status</th>
            <th className="num">Pages</th>
            <th className="num">Requests</th>
            <th className="num">Seen</th>
            <th className="num">New</th>
            <th className="num">Updated</th>
            <th className="num hide-sm">Duration</th>
            <th className="hide-sm">Error</th>
          </tr>
        </thead>
        <tbody>
          {syncs.map((sync) => (
            <tr key={sync.id}>
              <td className="muted-cell">{formatTimestamp(sync.at)}</td>
              <td>{sync.project || 'org discovery'}</td>
              <td>{sync.kind === 'discovery' ? 'Discovery' : 'Runs'}</td>
              <td>
                <Pill tone={syncTone(sync.status)} label={syncLabel(sync.status)} />
              </td>
              <td className="num">{sync.pages}</td>
              <td className="num">{sync.requests}</td>
              <td className="num">{sync.runs_seen}</td>
              <td className="num">{sync.runs_inserted}</td>
              <td className="num">{sync.runs_updated}</td>
              <td className="num hide-sm">{sync.duration_ms > 0 ? `${Math.round(sync.duration_ms)} ms` : '—'}</td>
              <td className="hide-sm muted-cell">{sync.error || '—'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

export function StatusPage({
  snapshot,
  now = snapshot.fetchedAt,
  staleError = null,
}: {
  snapshot: Snapshot
  now?: Date
  staleError?: string | null
}) {
  const { status, projects, runs, syncs } = snapshot
  const tone = overallTone[status.overall]
  const copy = overallCopy[status.overall]
  const lastSync = status.last_sync

  return (
    <main className="page">
      <header className="page-head">
        <div>
          <h1>CI Status</h1>
          <p className="subtitle">GitHub Actions health for the tracked organization</p>
        </div>
        <div className="updated">
          <span>Updated {relativeTime(snapshot.fetchedAt.toISOString(), now)}</span>
          <span>Auto refresh every 30s</span>
        </div>
      </header>

      <section className={`banner tone-${tone}`} aria-live="polite">
        <StatusIcon tone={tone} />
        <div className="banner-copy">
          <h2>{copy.title}</h2>
          <p>{copy.description}</p>
        </div>
        <div className="banner-meta">
          <strong>{formatRate(status.totals_24h.success_rate)}</strong>
          <span>
            success · {formatCount(status.totals_24h.total)} runs · last 24h
          </span>
        </div>
      </section>

      {!status.ingestion_healthy && (
        <div className="alert" role="status">
          <StatusIcon tone="warning" size={20} />
          <div>
            <strong>Ingestion is delayed</strong>
            <p>
              {lastSync
                ? `Last sync ${relativeTime(lastSync.at, now)} · ${lastSync.status} · ${lastSync.requests} requests`
                : 'No sync has run yet.'}
            </p>
            {lastSync?.error && <code>{lastSync.error}</code>}
          </div>
        </div>
      )}

      {staleError && (
        <div className="alert" role="status">
          <StatusIcon tone="warning" size={20} />
          <div>
            <strong>Refresh failed</strong>
            <p>Showing the last successful data. {staleError}</p>
          </div>
        </div>
      )}

      <div className="tiles">
        <div className="tile">
          <span>Runs · 30d</span>
          <strong>{formatCount(status.totals_30d.total)}</strong>
        </div>
        <div className="tile">
          <span>Success · 30d</span>
          <strong>{formatRate(status.totals_30d.success_rate)}</strong>
        </div>
        <div className="tile">
          <span>P50 duration · 30d</span>
          <strong>{formatDuration(status.totals_30d.p50_s)}</strong>
        </div>
        <div className="tile">
          <span>P95 duration · 30d</span>
          <strong>{formatDuration(status.totals_30d.p95_s)}</strong>
        </div>
      </div>

      <section>
        <div className="section-head">
          <h2>Projects</h2>
          <Legend />
        </div>
        <div className="cards">
          {projects.length === 0 ? (
            <p className="state">No projects discovered yet.</p>
          ) : (
            projects.map((project) => <ProjectCard key={project.id} project={project} now={now} />)
          )}
        </div>
      </section>

      <section>
        <div className="section-head">
          <h2>Recent runs</h2>
          <span className="muted">Latest 20 runs across all projects</span>
        </div>
        <RecentRuns runs={runs} now={now} />
      </section>

      <section>
        <div className="section-head">
          <h2>Ingestion health</h2>
          <span className="muted">Pull attempts, page budget, and stored rows</span>
        </div>
        <IngestionTable syncs={syncs} now={now} />
      </section>

      <footer className="footer">
        <span>Source: GitHub Actions REST API · public repositories only</span>
        <span>All times UTC</span>
      </footer>
    </main>
  )
}
