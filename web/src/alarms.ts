// Active alarms, put together by host: one outage can raise several rules, and it is still one outage.
import type { ActiveAlert } from './api'

export interface HostAlarms {
  targetId: number
  targetName: string
  /** Start of the oldest alarm of the host. */
  since: string
  alarms: ActiveAlert[]
}

/** One entry per host, the oldest first, with its alarms in the order they started. */
export function byHost(alarms: ActiveAlert[]): HostAlarms[] {
  const hosts = new Map<number, HostAlarms>()
  for (const a of alarms.slice().sort((x, y) => Date.parse(x.since) - Date.parse(y.since))) {
    const host = hosts.get(a.targetId)
    if (host) host.alarms.push(a)
    else hosts.set(a.targetId, { targetId: a.targetId, targetName: a.targetName, since: a.since, alarms: [a] })
  }
  return [...hosts.values()]
}
