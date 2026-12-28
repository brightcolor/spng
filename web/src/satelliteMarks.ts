// Which satellites measure a host or the hosts of a folder, and how they are doing.
import type { Check, Target } from './api'
import { t } from './i18n'

/** How a satellite is doing: it delivers, it is silent, it never called in, or nobody can run it. */
export type SatelliteState = 'connected' | 'offline' | 'waiting' | 'no_token'

export interface SatelliteMark {
  pathId: number
  name: string
  state: SatelliteState
}

/** The states from the one that needs a look most to the quiet one; a mark for several satellites shows the first. */
const URGENCY: SatelliteState[] = ['offline', 'no_token', 'waiting', 'connected']

const KNOWN = new Set<string>(URGENCY)

function collect(checks: Check[], wanted: (targetId: number) => boolean): SatelliteMark[] {
  const found = new Map<number, SatelliteMark>()
  for (const c of checks) {
    if (!c.enabled || !wanted(c.targetId)) continue
    for (const p of c.paths ?? []) {
      if (p.kind !== 'agent' || !p.enabled || found.has(p.pathId)) continue
      // A server from before the state was sent names the kind at most; the mark then stays quiet.
      found.set(p.pathId, { pathId: p.pathId, name: p.name, state: KNOWN.has(p.satellite ?? '') ? (p.satellite as SatelliteState) : 'connected' })
    }
  }
  return [...found.values()].sort((a, b) => a.name.localeCompare(b.name))
}

/** The satellites that measure a host, by name. */
export function satellitesOfHost(checks: Check[], targetId: number): SatelliteMark[] {
  return collect(checks, (id) => id === targetId)
}

/** The satellites that measure a host somewhere below a folder, by name. */
export function satellitesBelow(targets: Target[], checks: Check[], folderId: number): SatelliteMark[] {
  const kids = new Map<number, Target[]>()
  for (const x of targets) kids.set(x.parentId, [...(kids.get(x.parentId) ?? []), x])
  const hosts = new Set<number>()
  const seen = new Set<number>()
  const walk = (id: number) => {
    for (const x of kids.get(id) ?? []) {
      if (seen.has(x.id)) continue
      seen.add(x.id)
      if (x.kind === 'host') hosts.add(x.id)
      else walk(x.id)
    }
  }
  walk(folderId)
  return collect(checks, (id) => hosts.has(id))
}

/** The state a mark for several satellites shows: the one that needs a look most. */
export function worstSatellite(marks: SatelliteMark[]): SatelliteState {
  return URGENCY.find((s) => marks.some((m) => m.state === s)) ?? 'connected'
}

/** The state of a satellite in words. */
export function satelliteStateName(state: SatelliteState): string {
  switch (state) {
    case 'connected': return t('connected')
    case 'offline': return t('offline')
    case 'waiting': return t('not connected yet')
    case 'no_token': return t('without a token')
  }
}

/** What a mark says to a screen reader and in its tooltip: who measures, and how each satellite is doing. */
export function satelliteLabel(marks: SatelliteMark[], folder = false): string {
  const list = marks.map((m) => t('{name} ({state})', { name: m.name, state: satelliteStateName(m.state) })).join(', ')
  if (folder) return marks.length === 1 ? t('Hosts here are measured by the satellite {list}', { list }) : t('Hosts here are measured by the satellites {list}', { list })
  return marks.length === 1 ? t('Measured by the satellite {list}', { list }) : t('Measured by the satellites {list}', { list })
}
