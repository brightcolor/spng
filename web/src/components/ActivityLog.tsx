import { useCallback, useEffect, useState } from 'preact/hooks'
import { api, type AuditEntry } from '../api'
import { t } from '../i18n'
import { Button } from '../ui/Button'
import { Empty, Skeleton } from '../ui/Controls'
import { SectionTitle } from '../ui/Page'
import { Alert } from './Alert'

/** Who signed in and who changed what, newest first. */
export function ActivityLog() {
  const [entries, setEntries] = useState<AuditEntry[] | null>(null)
  const [more, setMore] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const load = useCallback(async (before?: number) => {
    setBusy(true)
    try {
      const r = await api.audit(before)
      setEntries((cur) => (before ? [...(cur ?? []), ...r.events] : r.events))
      setMore(r.more)
      setError(null)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(false)
    }
  }, [])
  useEffect(() => { void load() }, [load])
  const th = 'px-4 py-2 font-medium'
  return (
    <section aria-labelledby="activity-title">
      <SectionTitle id="activity-title" actions={<Button size="sm" disabled={busy} onClick={() => void load()}>{t('Refresh')}</Button>}>{t('Activity log')}</SectionTitle>
      <p class="mb-3 text-muted-foreground">{t('Who signed in and who changed what. Passwords, tokens and the addresses of channels are left out.')}</p>
      <Alert error={error} />
      {!entries && !error && <Skeleton class="h-40 rounded-xl" />}
      {entries?.length === 0 && <Empty title={t('Nothing happened yet')} body={t('Sign-ins and changes show up here from now on.')} />}
      {entries && entries.length > 0 && (
        <div class="overflow-x-auto rounded-xl border bg-card shadow-xs">
          <table class="w-full text-left text-[13px]">
            <thead class="bg-muted/60 text-xs text-muted-foreground">
              <tr><th scope="col" class={th}>{t('Time')}</th><th scope="col" class={th}>{t('What')}</th><th scope="col" class={th}>{t('Who')}</th></tr>
            </thead>
            <tbody>
              {entries.map((e) => (
                <tr key={e.id} class="border-t align-top">
                  <td class="whitespace-nowrap px-4 py-2.5 num text-muted-foreground"><time dateTime={e.at}>{new Date(e.at).toLocaleString()}</time></td>
                  <td class="min-w-56 px-4 py-2.5">
                    <p><span class="font-medium">{e.title}</span>{e.subject && <span class="break-words">{': '}{e.subject}</span>}</p>
                    {e.detail && <p class="mt-0.5 break-words text-xs text-muted-foreground">{e.detail}</p>}
                  </td>
                  <td class="px-4 py-2.5">
                    <p>{e.user || t('Unknown name')}</p>
                    {e.client && <p class="mt-0.5 font-mono text-xs text-muted-foreground">{e.client}</p>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {more && entries && <Button class="mt-3" disabled={busy} onClick={() => void load(entries[entries.length - 1]!.id)}>{busy ? t('Loading…') : t('Show older entries')}</Button>}
    </section>
  )
}
