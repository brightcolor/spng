import type { ActiveAlert } from '../api'
import { t } from '../i18n'
import { linkClick } from '../router'
import { sinceText } from '../status'
import { Icon } from './Icon'

/** The alarms that are active on a host, above its graph: what the rule says, since when, and the way to the
 * newest path trace and to the rule. `here` is the address of the page of the host. */
export function HostAlarmStrip({ alarms, here }: { alarms: ActiveAlert[]; here: string }) {
  if (!alarms.length) return null
  const link = 'touch-area font-medium underline underline-offset-2'
  return (
    <section aria-label={t('Active alarms of this host')} class="mb-4 rounded-xl border border-bad/30 bg-bad-soft px-4 py-3 text-[13px]">
      <ul class="space-y-2">
        {alarms.map((a) => (
          <li key={`${a.ruleId}-${a.checkId}`} class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
            <span class="flex min-w-0 items-baseline gap-2 text-bad"><Icon name="alarms" class="translate-y-0.5" /><strong class="font-semibold">{a.ruleName}</strong><span>{t('since {since}', { since: sinceText(a.since) })}</span></span>
            <span class="min-w-0 flex-1 basis-64">{a.message}</span>
            <a class={link} href={`/alerts?rule=${a.ruleId}`} onClick={linkClick}>{t('Open the rule')}</a>
          </li>
        ))}
      </ul>
      <p class="mt-2"><a class={link} href={`${here}?tab=traces`} onClick={linkClick}>{t('Show the newest path trace')}</a></p>
    </section>
  )
}
