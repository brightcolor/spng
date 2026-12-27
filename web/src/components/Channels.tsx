import { useCallback, useEffect, useState } from 'preact/hooks'
import { api, type Channel, type TestResult } from '../api'
import { channelAddress, CHANNEL_SERVICES, initialValues, type ChannelValues } from '../channels'
import { CHANNEL_EXAMPLES } from '../defaults'
import { t, tn } from '../i18n'
import { Alert } from './Alert'
import { Icon } from './Icon'
import { Button, cn } from '../ui/Button'
import { Empty, Switch } from '../ui/Controls'
import { Dialog } from '../ui/Dialog'
import { Disclosure } from '../ui/Disclosure'
import { confirmAction, Field, inputClass } from '../ui/Feedback'
import { Menu } from '../ui/Menu'
import { SectionTitle } from '../ui/Page'

/** The choice of the form beside the services of channels.ts: an address typed by hand, or the saved one. */
const OTHER = 'other'
const KEEP = 'keep'

interface Draft {
  id?: number
  name: string
  sendEnded: boolean
}

const when = (iso: string) => new Date(iso).toLocaleString()

function Status({ c }: { c: Channel }) {
  if (c.lastOk === null || !c.lastAt) return <span class="text-muted-foreground">{t('Not used yet')}</span>
  if (c.lastOk) return <span class="text-ok">{t('Delivered {time}', { time: when(c.lastAt) })}</span>
  return <span class="text-bad">{t('Failed {time}: {reason}', { time: when(c.lastAt), reason: c.lastError })}</span>
}

/** What a service answered word for word, for whoever has to look deeper. */
function Raw({ text }: { text?: string }) {
  if (!text) return null
  return <Disclosure title={t('Details')} class="text-foreground"><p class="break-words pb-1 font-mono text-xs text-muted-foreground">{text}</p></Disclosure>
}

function TestNote({ r }: { r: TestResult }) {
  return <div role="status" class={cn('mt-1 text-xs', r.ok ? 'text-ok' : 'text-bad')}>{r.message} {r.hint}<Raw text={r.detail} /></div>
}

function ChannelForm({ draft, onCancel, onSaved }: { draft: Draft; onCancel: () => void; onSaved: () => void }) {
  const [d, setD] = useState(draft)
  const [error, setError] = useState<unknown>(null)
  const [result, setResult] = useState<TestResult | null>(null)
  const [busy, setBusy] = useState(false)
  const editing = d.id !== undefined
  const [service, setService] = useState(editing ? KEEP : CHANNEL_SERVICES[0]!.id)
  const [values, setValues] = useState<ChannelValues>(editing ? {} : initialValues(CHANNEL_SERVICES[0]!))
  const [raw, setRaw] = useState('')
  const [problems, setProblems] = useState<Record<string, string>>({})
  const guided = CHANNEL_SERVICES.find((s) => s.id === service)
  const set = (patch: Partial<Draft>) => setD((cur) => ({ ...cur, ...patch }))
  const choose = (id: string) => {
    const next = CHANNEL_SERVICES.find((s) => s.id === id)
    setService(id)
    setValues(next ? initialValues(next) : {})
    setProblems({})
    setResult(null)
    setError(null)
  }
  const type = (id: string, value: string) => {
    setValues((cur) => ({ ...cur, [id]: value }))
    setProblems(({ [id]: _, ...rest }) => rest)
    setResult(null)
  }

  /** The address to send: undefined keeps the saved one, null means that something is missing. */
  const address = (): string | undefined | null => {
    if (service === KEEP) return undefined
    const made = guided ? channelAddress(guided, values) : { url: raw.trim(), problems: raw.trim() ? {} : { raw: 'Fill in this field.' } as Record<string, string> }
    setProblems(made.problems)
    return made.url || null
  }
  const run = async (work: (url: string | undefined) => Promise<void>) => {
    const url = address()
    setError(null)
    setResult(null)
    if (url === null) return
    setBusy(true)
    try { await work(url) } catch (err) { setError(err) } finally { setBusy(false) }
  }
  const submit = (e: Event) => {
    e.preventDefault()
    void run(async (url) => {
      const body = { name: d.name.trim(), sendEnded: d.sendEnded, ...(url ? { url } : {}) }
      if (editing) await api.patchChannel(d.id as number, body)
      else await api.createChannel(body)
      onSaved()
    })
  }
  const test = () => run(async (url) => { setResult(await api.testChannel({ ...(editing ? { id: d.id } : {}), ...(url ? { url } : {}) })) })

  const title = editing ? t('Edit channel') : t('Add channel')
  return (
    <Dialog wide title={title} onClose={onCancel}>
      <form class="space-y-5" onSubmit={submit} aria-label={title} noValidate>
        <Field label={t('Service')} help={guided && t(guided.intro)}>
          <select class={inputClass} value={service} onChange={(e) => choose(e.currentTarget.value)}>
            {editing && <option value={KEEP}>{t('Keep the saved address')}</option>}
            {CHANNEL_SERVICES.map((s) => <option key={s.id} value={s.id}>{t(s.label)}</option>)}
            <option value={OTHER}>{t('Other service')}</option>
          </select>
        </Field>
        {guided && (
          <div key={guided.id} class="grid items-start gap-4 sm:grid-cols-2">
            {guided.fields.map((f) => (
              <Field key={f.id} label={f.optional ? t('{label} (optional)', { label: t(f.label) }) : t(f.label)} help={f.help && t(f.help)} error={problems[f.id] && t(problems[f.id]!)} class={guided.fields.length === 1 ? 'sm:col-span-2' : ''}>
                <input class={inputClass} type={(f.type ?? 'text') as 'text'} inputMode={f.type === 'number' ? 'numeric' : undefined} autocomplete={f.type === 'password' ? 'new-password' : 'off'} spellcheck={false}
                  aria-invalid={!!problems[f.id]} value={values[f.id] ?? ''} placeholder={f.placeholder} onInput={(e) => type(f.id, e.currentTarget.value)} />
              </Field>
            ))}
          </div>
        )}
        {service === OTHER && (
          <>
            <Field label={t('Address of the service')} error={problems.raw && t(problems.raw)}
              help={t('Every service has its own form of address. The documentation of Shoutrrr lists them.')}>
              <input class={cn(inputClass, 'font-mono text-xs')} type="text" autocomplete="off" spellcheck={false} aria-invalid={!!problems.raw} value={raw} placeholder="ntfy://ntfy.sh/MY-TOPIC"
                onInput={(e) => { setRaw(e.currentTarget.value); setProblems({}); setResult(null) }} />
            </Field>
            <Disclosure title={t('Examples')} framed>
              <ul class="space-y-1 border-t p-3">
                {CHANNEL_EXAMPLES.map((x) => (
                  <li key={x.id} class="flex items-center gap-2 text-[13px]">
                    <span class="w-24 shrink-0 font-medium">{x.label}</span>
                    <button type="button" class="min-w-0 truncate rounded px-1.5 py-0.5 text-left font-mono text-xs hover:bg-hover" onClick={() => { setRaw(x.url); setProblems({}) }}><code>{x.url}</code></button>
                  </li>
                ))}
              </ul>
            </Disclosure>
          </>
        )}
        {service !== KEEP && <p class="text-xs text-muted-foreground">{t('Tokens and passwords are stored encrypted and never shown again.')}</p>}
        <Field label={t('Name (optional)')} help={t('Shown in the list of channels; empty uses the name of the service.')}>
          <input class={inputClass} type="text" value={d.name} onInput={(e) => set({ name: e.currentTarget.value })} />
        </Field>
        <label class="flex items-center gap-2.5 text-sm"><input type="checkbox" class="size-4 accent-[var(--brand)]" checked={d.sendEnded} onChange={(e) => set({ sendEnded: e.currentTarget.checked })} /> {t('Also send a message when an alarm ends')}</label>
        <Alert error={error} />
        {result && (
          <div class={cn('rounded-lg border px-3 py-2 text-[13px]', result.ok ? 'border-ok/25 bg-ok-soft' : 'border-bad/25 bg-bad-soft text-bad')} role={result.ok ? 'status' : 'alert'}>
            <strong class="font-medium">{result.message}</strong>{result.hint && <span> {result.hint}</span>}
            <Raw text={result.detail} />
          </div>
        )}
        <div class="sticky -bottom-4 -mx-5 flex flex-wrap justify-end gap-2 border-t bg-card px-5 py-3">
          <Button onClick={onCancel}>{t('Cancel')}</Button>
          <Button onClick={() => void test()} disabled={busy}>{t('Send test message')}</Button>
          <Button type="submit" variant="default" disabled={busy}>{t('Save channel')}</Button>
        </div>
      </form>
    </Dialog>
  )
}

/** The channels that carry alarms to people, with a test message for each. */
export function Channels() {
  const [channels, setChannels] = useState<Channel[]>([])
  const [form, setForm] = useState<Draft | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [loaded, setLoaded] = useState(false)
  const [tests, setTests] = useState<Record<number, TestResult>>({})

  const load = useCallback(async () => {
    try {
      setChannels((await api.channels()).channels)
      setError(null)
      setLoaded(true)
    } catch (e) {
      setError(e)
    }
  }, [])
  useEffect(() => { void load() }, [load])

  const run = async (fn: () => Promise<unknown>) => {
    try { await fn(); setError(null); void load() } catch (e) { setError(e) }
  }
  const test = async (c: Channel) => {
    try {
      const r = await api.testChannel({ id: c.id })
      setTests((cur) => ({ ...cur, [c.id]: r }))
      void load()
    } catch (e) {
      setError(e)
    }
  }

  const remove = async (c: Channel) => {
    const ok = await confirmAction({ title: t('Delete the channel "{name}"?', { name: c.name }), body: t('Alarms no longer reach this service. This cannot be undone.'), action: t('Delete channel'), danger: true })
    if (ok) void run(() => api.deleteChannel(c.id))
  }
  const th = 'px-4 py-2 text-left font-medium'
  return (
    <section aria-labelledby="notify-title">
      <SectionTitle id="notify-title" actions={<Button size="sm" onClick={() => setForm({ name: '', sendEnded: true })}><Icon name="plus" />{t('Add channel')}</Button>}>{t('Notifications')}</SectionTitle>
      <p class="mb-3 text-muted-foreground">{t('Every alarm that starts or ends goes to each channel that is turned on, for example as a message to your phone or as an email.')}</p>
      <Alert error={error} />
      {loaded && channels.length === 0 && (
        <Empty title={t('No channel yet')} body={t('Alarms show up in this interface only. Add a channel to get them as a message.')} />
      )}
      {channels.length > 0 && (
        <div class="relative overflow-x-auto rounded-xl border bg-card shadow-xs">
          <table class="w-full text-[13px]">
            <thead class="bg-muted/60 text-xs text-muted-foreground">
              <tr><th class="w-14 px-4 py-2 text-left font-medium">{t('On')}</th><th class={th}>{t('Channel')}</th><th class="w-28"><span class="sr-only">{t('Actions')}</span></th></tr>
            </thead>
            <tbody>
              {channels.map((c) => (
                <tr key={c.id} class={cn('border-t align-top', !c.enabled && 'text-muted-foreground')}>
                  <td class="px-4 py-3"><Switch hideLabel label={t('Active: {name}', { name: c.name })} checked={c.enabled} onChange={() => run(() => api.patchChannel(c.id, { enabled: !c.enabled }))} /></td>
                  <td class="px-4 py-3">
                    <p class="flex flex-wrap items-center gap-x-2">
                      <span class="font-medium text-foreground">{c.name}</span>{!c.enabled && <span>({t('off')})</span>}
                      <code class="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">{c.scheme}</code>
                    </p>
                    <p class="mt-1 text-xs"><Status c={c} /></p>
                    {c.lastOk === false && <Raw text={c.lastErrorDetail} />}
                    {(c.waiting ?? 0) > 0 && (
                      <p class="mt-1 flex items-center gap-1.5 text-xs text-warn" role="status">
                        <Icon name="clock" class="size-3.5 shrink-0" />
                        {tn(c.waiting ?? 0, '{n} message waits and is tried again.', '{n} messages wait and are tried again.', { n: c.waiting ?? 0 })}
                      </p>
                    )}
                    {tests[c.id] && <TestNote r={tests[c.id] as TestResult} />}
                  </td>
                  <td class="px-3 py-2">
                    <div class="flex justify-end gap-1">
                      <Button size="sm" onClick={() => setForm({ id: c.id, name: c.name, sendEnded: c.sendEnded })}>{t('Edit')}</Button>
                      <Menu label={t('More actions for {name}', { name: c.name })} items={[
                        { label: t('Send test message'), onSelect: () => void test(c) },
                        { label: t('Delete'), danger: true, onSelect: () => void remove(c) },
                      ]} />
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {form && <ChannelForm draft={form} onCancel={() => setForm(null)} onSaved={() => { setForm(null); void load() }} />}
    </section>
  )
}
