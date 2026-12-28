import { satelliteLabel, worstSatellite, type SatelliteMark as Mark, type SatelliteState } from '../satelliteMarks'
import { cn } from '../ui/Button'
import { Icon, type IconName } from './Icon'

/** One icon and one colour per state, so the mark reads without its words. */
const LOOK: Record<SatelliteState, { icon: IconName; tone: string }> = {
  connected: { icon: 'satellite', tone: 'text-muted-foreground' },
  waiting: { icon: 'satellite-waiting', tone: 'text-muted-foreground' },
  offline: { icon: 'satellite-off', tone: 'text-warn' },
  no_token: { icon: 'satellite-off', tone: 'text-warn' },
}

/**
 * Says that satellites measure a host, or the hosts of a folder, and how they are doing. In a list it is the icon
 * alone; with names it is a pill for the header of a page. Nothing is drawn where only the server measures.
 */
export function SatelliteMark({ marks, names = false, folder = false, class: cls }: { marks: Mark[]; /** Shows the names next to the icon. */ names?: boolean; /** The marks are those of the hosts below a folder. */ folder?: boolean; class?: string }) {
  if (marks.length === 0) return null
  const state = worstSatellite(marks)
  const look = LOOK[state]
  const label = satelliteLabel(marks, folder)
  if (!names) {
    return <span class={cn('inline-flex shrink-0', look.tone, cls)} role="img" aria-label={label} title={label} data-satellite={state}><Icon name={look.icon} class="size-3.5" /></span>
  }
  return (
    <span class={cn('inline-flex max-w-full items-center gap-1.5 rounded-full border px-2 py-0.5 text-xs font-medium', state === 'offline' || state === 'no_token' ? 'border-warn/25 bg-warn-soft text-warn' : 'bg-muted text-muted-foreground', cls)}
      role="img" aria-label={label} title={label} data-satellite={state}>
      <Icon name={look.icon} class="size-3.5 shrink-0" />
      <span class="truncate">{marks.map((m) => m.name).join(', ')}</span>
    </span>
  )
}
