import { useCallback, useEffect, useState } from 'preact/hooks'
import { api, type SettingItem } from '../api'
import { ActivityLog } from '../components/ActivityLog'
import { Alert } from '../components/Alert'
import { t, tn } from '../i18n'
import { Icon } from '../components/Icon'
import { Button, cn } from '../ui/Button'
import { Badge, Skeleton, Switch } from '../ui/Controls'
import { Disclosure } from '../ui/Disclosure'
import { confirmAction, inputClass, toast } from '../ui/Feedback'
import { navigate, useLeaveGuard, useSearch } from '../router'
import { useApp } from '../state'
import { Page, PageHeader } from '../ui/Page'

/** The sections of the page, in their order; the server says which one a setting belongs to. */
const SECTIONS: Array<{ id: string; title: string; about: string }> = [
  { id: 'measuring', title: 'Measuring', about: 'How often and how much is measured, when a host counts as down, traces and graphs.' },
  { id: 'checks', title: 'Checks by protocol', about: 'The defaults of every kind of check. A single check can override most of them.' },
  { id: 'alarms', title: 'Alarms and notifications', about: 'What new rules start with, how alarms are collected and how messages are sent.' },
  { id: 'hosts', title: 'Hosts and data', about: 'What may be monitored, how hosts are added and how long measurements are kept.' },
  { id: 'access', title: 'Access and security', about: 'Sign-in, passwords, sessions, limits and the activity log.' },
  { id: 'server', title: 'Server', about: 'The web server, the database and its copies, satellites and the interface.' },
]

/** Titles of the parts of a section, in their order on the page. A key belongs to the longest prefix listed here;
 * others group by their first part and come last. */
const PART_TITLES: Record<string, string> = {
  check: 'Rounds',
  status: 'State of hosts',
  health: 'Health of measuring',
  target: 'Networks and limits',
  trace: 'Traces',
  graph: 'Graphs',
  uplink: 'Uplinks',
  'probe.icmp': 'Ping',
  'probe.tcp': 'TCP port',
  'probe.http': 'Website (HTTP)',
  'probe.dns': 'DNS',
  'probe.tls': 'TLS',
  'probe.ntp': 'NTP',
  'probe.socket': 'Socket',
  'probe.imap': 'IMAP sign-in',
  'probe.pop3': 'POP3 sign-in',
  'probe.smtp': 'SMTP sign-in',
  'probe.jmap': 'JMAP sign-in',
  'probe.ftp': 'FTP sign-in',
  'probe.ssh': 'SSH sign-in',
  'probe.sftp': 'SFTP sign-in',
  'probe.redis': 'Redis sign-in',
  'probe.postgres': 'PostgreSQL sign-in',
  'probe.mysql': 'MySQL sign-in',
  'probe.ldap': 'LDAP sign-in',
  'probe.mail': 'All checks with a sign-in',
  'probe.login': 'Wrong sign-ins (depth reject)',
  alerts: 'Alarms',
  notify: 'Notifications',
  retention: 'Keeping measurements',
  trash: 'Trash',
  detect: 'Adding hosts',
  import: 'Import',
  auth: 'Sign-in',
  session: 'Sessions',
  audit: 'Activity log',
  api: 'Limits of the API',
  security: 'Keys',
  server: 'Web server',
  data: 'Storage',
  store: 'Database',
  backup: 'Copies of the database',
  satellite: 'Satellites',
  ui: 'Interface',
}
const PART_ORDER = Object.keys(PART_TITLES)
const placeOf = (part: string) => { const i = PART_ORDER.indexOf(part); return i < 0 ? PART_ORDER.length : i }

export function partOf(key: string): string {
  const parts = key.split('.')
  for (let n = parts.length - 1; n > 0; n--) {
    const prefix = parts.slice(0, n).join('.')
    if (PART_TITLES[prefix]) return prefix
  }
  return parts[0] ?? ''
}

/** The readable name of a setting, as the messages of the server call it. */
const nameOf = (item: SettingItem) => item.title || item.key

/** What is wrong with a typed number, in the words of the page; undefined when it fits. */
export function problemOf(item: SettingItem, value: string): string | undefined {
  if (item.type !== 'number' || item.fixed || item.options || (item.allowEmpty && !value.trim())) return undefined
  const text = value.trim()
  const unit = item.unit ? ` ${item.unit}` : ''
  const range = item.min !== undefined && item.max !== undefined ? t('Enter a whole number from {min} to {max}{unit}.', { min: item.min, max: item.max, unit }) : t('Enter a whole number.')
  if (!/^-?\d+$/.test(text)) return t('"{name}" needs a whole number.', { name: nameOf(item) }) + ' ' + range
  const n = Number(text)
  if ((item.min !== undefined && n < item.min) || (item.max !== undefined && n > item.max)) return t('{n}{unit} is outside the range of "{name}".', { n: text, unit, name: nameOf(item) }) + ' ' + range
  return undefined
}

function boundsOf(item: SettingItem): string {
  if (item.min !== undefined || item.max !== undefined) return t('Allowed: {min} to {max}', { min: item.min ?? '…', max: item.max ?? '…' }) + (item.unit ? ` ${item.unit}` : '')
  return item.unit ? t('Unit: {unit}', { unit: item.unit }) : ''
}

interface RowProps {
  item: SettingItem
  value: string
  error: unknown
  busy: boolean
  onInput: (value: string) => void
  onReset: () => void
}

/** Options that mean on and off, shown as a switch. */
const TOGGLES: Array<[string, string]> = [['on', 'off'], ['true', 'false'], ['yes', 'no']]
const toggleOf = (options?: string[]) => TOGGLES.find(([on, off]) => options?.length === 2 && options.includes(on) && options.includes(off))

function Row({ item, value, error, busy, onInput, onReset }: RowProps) {
  const id = `s-${item.key}`
  const changed = value !== item.value
  const toggle = toggleOf(item.options)
  const described = `${id}-help`
  const [left, setLeft] = useState(false) // the field was left once, so a mistake is worth a message
  const problem = left || error != null ? problemOf(item, value) : undefined
  return (
    <div class={cn('grid gap-3 px-5 py-4 md:grid-cols-[minmax(0,1fr)_minmax(14rem,20rem)] md:gap-6', changed && 'bg-warn-soft/60')}>
      <div class="min-w-0 space-y-1">
        <div class="flex flex-wrap items-center gap-2">
          <label for={id} class="font-medium">{nameOf(item)}</label>
          {item.saved && <Badge tone="neutral">{t('Changed from the default')}</Badge>}
          {changed && <Badge tone="warn">{t('Not saved yet')}</Badge>}
        </div>
        <p id={described} class="text-xs text-muted-foreground">{item.help} {boundsOf(item)}</p>
        {item.restart && !item.fixed && <p class="text-xs text-muted-foreground">{t('Takes effect after a restart of the server.')}</p>}
        {item.fixed && <p class="text-xs text-muted-foreground">{t('Set this in the configuration file or with an environment variable, then restart the server.')}</p>}
        <code class="block font-mono text-[11px] text-muted-foreground/80">{item.key}</code>
      </div>
      <div class="flex items-start gap-1.5">
        <div class="min-w-0 flex-1">
          {toggle ? (
            <span class="inline-flex h-9 items-center">
              <Switch id={id} hideLabel label={nameOf(item)} checked={value === toggle[0]} onChange={(on) => onInput(on ? toggle[0] : toggle[1])} />
            </span>
          ) : item.options ? (
            <select id={id} class={inputClass} aria-describedby={described} value={value} onChange={(e) => onInput(e.currentTarget.value)}>{item.options.map((o) => <option key={o}>{o}</option>)}</select>
          ) : item.type === 'list' ? (
            <textarea id={id} class={cn(inputClass, 'h-auto py-2 font-mono text-xs')} aria-describedby={described} rows={2} value={value} onInput={(e) => onInput(e.currentTarget.value)} />
          ) : (
            <div class="relative">
              <input id={id} class={cn(inputClass, item.type === 'number' && 'num', item.unit && 'pr-12')} aria-describedby={problem ? `${id}-problem` : described} aria-invalid={problem ? true : undefined} onBlur={() => setLeft(true)}
                type="text" inputMode={item.type === 'number' ? 'numeric' : undefined} value={value} readOnly={item.fixed} onInput={(e) => onInput(e.currentTarget.value)} />
              {item.unit && <span class="pointer-events-none absolute inset-y-0 right-3 grid place-items-center text-xs text-muted-foreground">{item.unit}</span>}
            </div>
          )}
          {problem && <p id={`${id}-problem`} class="mt-1.5 text-xs text-bad" role="alert">{problem}</p>}
        </div>
        <Button size="sm" variant="ghost" class={cn('mt-0.5 shrink-0', !item.saved && 'invisible')} disabled={busy || !item.saved} onClick={onReset}
          title={t('Back to the default: {value}', { value: item.default || t('(empty)') })}>{t('Reset')}</Button>
      </div>
      {item.warning && <div class="md:col-span-2"><Alert error={item.warning} kind="warning" /></div>}
      {error != null && !problem && <div class="md:col-span-2"><Alert error={error} /></div>}
    </div>
  )
}

export function Settings() {
  const app = useApp()
  const [items, setItems] = useState<SettingItem[]>([])
  const [problems, setProblems] = useState<string[]>([])
  const [error, setError] = useState<unknown>(null)
  const [draft, setDraft] = useState<Record<string, string>>({})
  const [errors, setErrors] = useState<Record<string, unknown>>({})
  const [busy, setBusy] = useState(false)
  const [query, setQuery] = useState('')
  const [onlyChanged, setOnlyChanged] = useState(false)
  const [loading, setLoading] = useState(true)
  const load = useCallback(() => {
    setLoading(true)
    setError(null)
    api.settings().then((r) => { setItems(r.settings); setProblems(r.problems ?? []) }).catch(setError).finally(() => setLoading(false))
  }, [])
  useEffect(load, [load])

  const update = (n: SettingItem) => setItems((all) => all.map((x) => (x.key === n.key ? n : x)))
  const valueOf = (i: SettingItem) => draft[i.key] ?? i.value
  const dirty = items.filter((i) => draft[i.key] !== undefined && draft[i.key] !== i.value)
  useLeaveGuard(dirty.length > 0, () => confirmAction({
    title: t('Leave the settings without saving?'),
    body: tn(dirty.length, '{count} change is not saved yet. It is lost when you leave the page.', '{count} changes are not saved yet. They are lost when you leave the page.', { count: dirty.length }),
    action: t('Leave without saving'),
  }))
  const chosen = new URLSearchParams(useSearch()).get('section')
  const section = SECTIONS.find((x) => x.id === chosen) ?? SECTIONS[0]!
  const open = (id: string) => { setQuery(''); setOnlyChanged(false); navigate(`/settings?section=${id}`); window.scrollTo?.(0, 0) }

  const saveAll = async () => {
    setBusy(true)
    const failed: Record<string, unknown> = {}
    const left: Record<string, string> = {}
    let saved = 0
    for (const i of dirty) {
      const problem = problemOf(i, draft[i.key]!)
      if (problem) {
        failed[i.key] = problem
        left[i.key] = draft[i.key]!
        continue
      }
      try {
        update(await api.putSetting(i.key, draft[i.key]!))
        saved++
      } catch (e) {
        failed[i.key] = e
        left[i.key] = draft[i.key]!
      }
    }
    setErrors(failed)
    setDraft(left)
    setBusy(false)
    if (saved) void app.reloadSettings()
    const failedCount = Object.keys(failed).length
    if (failedCount) toast(t('{saved} saved, {failed} not saved. The fields with a message say why.', { saved, failed: failedCount }), { kind: 'error' })
    else toast(tn(saved, '{saved} setting saved.', '{saved} settings saved.', { saved }), { kind: 'ok' })
  }
  const reset = async (i: SettingItem) => {
    setBusy(true)
    try {
      update(await api.resetSetting(i.key))
      void app.reloadSettings()
      setDraft(({ [i.key]: _, ...rest }) => rest)
      setErrors(({ [i.key]: _, ...rest }) => rest)
      toast(t('{name} is back at its default.', { name: nameOf(i) }), { kind: 'ok' })
    } catch (e) {
      setErrors((all) => ({ ...all, [i.key]: e }))
    } finally {
      setBusy(false)
    }
  }

  const q = query.trim().toLowerCase()
  const visible = items.filter((i) => (!onlyChanged || i.saved || draft[i.key] !== undefined)
    && (!q || i.key.toLowerCase().includes(q) || nameOf(i).toLowerCase().includes(q) || i.help.toLowerCase().includes(q)))
  // A search or the filter looks through every section; otherwise one section is open at a time.
  const across = q !== '' || onlyChanged
  const groupOf = (i: SettingItem) => i.group || 'server'
  const shown = across ? SECTIONS.filter((x) => visible.some((i) => groupOf(i) === x.id)) : [section]
  const partsOf = (id: string) => {
    const parts = new Map<string, SettingItem[]>()
    for (const i of visible) if (groupOf(i) === id) parts.set(partOf(i.key), [...(parts.get(partOf(i.key)) ?? []), i])
    return [...parts].sort((a, b) => placeOf(a[0]) - placeOf(b[0]))
  }
  const row = (i: SettingItem) => (
    <Row key={i.key} item={i} value={valueOf(i)} error={errors[i.key]} busy={busy}
      onInput={(v) => { setDraft((d) => ({ ...d, [i.key]: v })); setErrors(({ [i.key]: _, ...rest }) => rest) }} onReset={() => void reset(i)} />
  )
  const pending = (list: SettingItem[]) => list.filter((i) => draft[i.key] !== undefined && draft[i.key] !== i.value).length
  const pendingIn = (id: string) => pending(items.filter((i) => groupOf(i) === id))

  return (
    <Page>
      <PageHeader title={t('Settings')}
        description={t('Most changes apply right away; a setting that needs a restart says so. Reset returns to the default.')} />
      <div class="space-y-4">
        <Alert error={error} />
        {error != null && items.length === 0 && !loading && <Button onClick={load}>{t('Try again')}</Button>}
        {problems.map((p) => <Alert key={p} error={p} kind="warning" />)}
      </div>
      {loading && items.length === 0 && (
        <div class="space-y-4" role="status" aria-busy="true">
          <span class="sr-only">{t('Loading the settings…')}</span>
          {[0, 1, 2].map((n) => <Skeleton key={n} class="h-40 rounded-xl" />)}
        </div>
      )}
      <div class={cn('grid items-start gap-6 lg:grid-cols-[14rem_minmax(0,1fr)]', items.length === 0 && 'hidden')}>
        <nav class="hidden lg:sticky lg:top-4 lg:block" aria-label={t('Sections of the settings')}>
          <ul class="space-y-0.5">
            {SECTIONS.map((x) => {
              const on = !across && x.id === section.id
              return (
                <li key={x.id}>
                  <a href={`/settings?section=${x.id}`} aria-current={on ? 'true' : undefined} onClick={(e) => { if (e.button === 0 && !e.ctrlKey && !e.metaKey && !e.shiftKey) { e.preventDefault(); open(x.id) } }}
                    class={cn('flex min-h-9 items-center gap-2 rounded-md px-2.5 py-1.5 text-[13px]', on ? 'bg-hover font-medium text-foreground' : 'text-muted-foreground hover:bg-hover hover:text-foreground')}>
                    <span class="min-w-0 flex-1">{t(x.title)}</span>
                    {pendingIn(x.id) > 0 && <span class="size-1.5 shrink-0 rounded-full bg-warn" role="img" aria-label={t('Not saved yet')} />}
                  </a>
                </li>
              )
            })}
          </ul>
        </nav>
        <div class="min-w-0 space-y-6 pb-24">
          <div class="space-y-3">
            <div class="flex flex-wrap items-center gap-3" role="search">
              <div class="relative min-w-64 flex-1">
                <Icon name="search" class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <input type="search" class={cn(inputClass, 'pl-9')} aria-label={t('Find a setting')} value={query} onInput={(e) => setQuery(e.currentTarget.value)} placeholder={t('Find a setting, for example timeout or loss')} />
              </div>
              <Switch label={t('Only changed settings')} checked={onlyChanged} onChange={setOnlyChanged} />
            </div>
            <select class={cn(inputClass, 'lg:hidden')} aria-label={t('Section of the settings')} value={across ? '' : section.id} onChange={(e) => { if (e.currentTarget.value) open(e.currentTarget.value) }}>
              {across && <option value="">{t('Matches of every section')}</option>}
              {SECTIONS.map((x) => <option key={x.id} value={x.id}>{t(x.title)}</option>)}
            </select>
          </div>
          {across && visible.length === 0 && <p class="text-muted-foreground">{t('No setting matches. Change the search or show all settings.')}</p>}
          {shown.map((x) => (
            <section key={x.id} class="space-y-4" aria-labelledby={`section-${x.id}`}>
              <div>
                <h2 id={`section-${x.id}`} class="text-base font-semibold">{t(x.title)}</h2>
                {!across && <p class="mt-0.5 text-muted-foreground">{t(x.about)}</p>}
              </div>
              {x.id === 'access' && !across && <ActivityLog />}
              {partsOf(x.id).map(([part, list]) => {
                const title = t(PART_TITLES[part] ?? part)
                // Every kind of check has the same dozen defaults, so each kind opens on its own.
                if (x.id === 'checks') {
                  const changed = list.filter((i) => i.saved).length
                  return (
                    <Disclosure key={part} framed title={<h3 class="inline text-sm font-semibold">{title}</h3>} open={across || pending(list) > 0 || list.some((i) => errors[i.key] != null) || undefined}
                      note={changed > 0 ? <span class="text-xs font-normal text-muted-foreground">{t('{n} changed', { n: changed })}</span> : undefined}>
                      <div class="divide-y border-t">{list.map(row)}</div>
                    </Disclosure>
                  )
                }
                return (
                  <section key={part} class="overflow-hidden rounded-xl border bg-card shadow-xs" aria-labelledby={`part-${x.id}-${part}`}>
                    <h3 id={`part-${x.id}-${part}`} class="border-b bg-muted/40 px-5 py-3 text-sm font-semibold">{title}</h3>
                    <div class="divide-y">{list.map(row)}</div>
                  </section>
                )
              })}
            </section>
          ))}
        </div>
      </div>
      {dirty.length > 0 && (
        <div class="fixed inset-x-0 bottom-4 z-30 flex justify-center px-4" role="region" aria-label={t('Unsaved changes')}>
          <div class="flex items-center gap-3 rounded-xl border bg-popover py-2 pl-4 pr-2 shadow-lg">
            <span class="size-2 rounded-full bg-warn" aria-hidden="true" />
            <span role="status" class="text-[13px] font-medium">{tn(dirty.length, '{count} unsaved change', '{count} unsaved changes', { count: dirty.length })}</span>
            <Button size="sm" variant="ghost" onClick={() => { setDraft({}); setErrors({}) }} disabled={busy}>{t('Discard')}</Button>
            <Button size="sm" variant="default" onClick={() => void saveAll()} disabled={busy}>{busy ? t('Saving…') : t('Save changes')}</Button>
          </div>
        </div>
      )}
    </Page>
  )
}
