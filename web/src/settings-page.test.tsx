import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/preact'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { answer, prepare, serve } from './test-api'

const settings = [
  { key: 'check.step_seconds', title: 'Step', group: 'measuring', value: '30', default: '30', saved: false, type: 'number', unit: 's', min: 1, max: 3600, help: 'How often a check runs.' },
  { key: 'probe.icmp.count', title: 'Measurements per round', group: 'checks', value: '20', default: '20', saved: false, type: 'number', min: 1, max: 100, help: 'Packets per round.' },
  { key: 'server.listen', title: 'Address of the web server', group: 'server', value: ':8080', default: ':8080', saved: false, type: 'text', help: 'The address the server listens on.', restart: true },
]
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status })

/** Opens the settings page. With hold the list of settings arrives only once release is called; with fail the
 * server refuses the list until heal is called. */
function open(o: { hold?: boolean; fail?: boolean } = {}): { release: () => void; heal: () => void } {
  let release = () => {}
  const gate = o.hold ? new Promise<void>((done) => { release = done }) : Promise.resolve()
  let failing = Boolean(o.fail)
  serve({ checks: [], respond: (c) => (c.method === 'GET' && /\/api\/v1\/settings$/.test(c.url) ? json({ settings, problems: [] }) : undefined) })
  const inner = vi.mocked(globalThis.fetch).getMockImplementation()!
  vi.mocked(globalThis.fetch).mockImplementation(async (input, init) => {
    if ((init?.method ?? 'GET') === 'GET' && /\/api\/v1\/settings$/.test(String(input))) {
      await gate
      if (failing) { return json({ error: { code: 'database_busy', message: 'The database is busy.', hint: 'Try again in a moment.' } }, 503) }
    }
    return inner(input, init)
  })
  render(<App />)
  return { release, heal: () => { failing = false } }
}

beforeEach(() => prepare('/settings'))
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  history.pushState(null, '', '/')
})

describe('the settings page while it loads', () => {
  it('says that the settings are loading until they arrive', async () => {
    const { release } = open({ hold: true })
    expect((await screen.findByText('Loading the settings…')).closest('[aria-busy="true"]')).toBeTruthy()
    expect(screen.queryByText('No setting matches. Change the search or show all settings.')).toBeNull()
    // The list has not arrived: the page shows no setting yet.
    await new Promise((later) => setTimeout(later, 50))
    expect(screen.queryByLabelText('Step')).toBeNull()
    release()
    expect(await screen.findByLabelText('Step')).toBeTruthy()
    expect(screen.queryByText(/Loading the settings/)).toBeNull()
  })

  it('offers to try again when the settings could not be loaded', async () => {
    const { heal } = open({ fail: true })
    expect(await screen.findByText('The database is busy.')).toBeTruthy()
    expect(screen.queryByText(/Loading the settings/)).toBeNull()
    heal()
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(await screen.findByLabelText('Step')).toBeTruthy()
    expect(screen.queryByText('The database is busy.')).toBeNull()
  })
})

describe('the sections of the settings', () => {
  it('shows one section at a time and keeps it in the address', async () => {
    open()
    expect(await screen.findByLabelText('Step')).toBeTruthy()
    const nav = screen.getByRole('navigation', { name: 'Sections of the settings' })
    expect(within(nav).getAllByRole('link').map((a) => a.textContent)).toEqual(['Measuring', 'Checks by protocol', 'Alarms and notifications', 'Hosts and data', 'Access and security', 'Server'])
    fireEvent.click(within(nav).getByRole('link', { name: 'Server' }))
    expect(await screen.findByLabelText('Address of the web server')).toBeTruthy()
    expect(screen.queryByLabelText('Step')).toBeNull()
    expect(location.search).toBe('?section=server')
    expect(within(nav).getByRole('link', { name: 'Server' }).getAttribute('aria-current')).toBe('true')
  })

  it('has a list of the sections for a small screen', async () => {
    open()
    const list = await screen.findByRole('combobox', { name: 'Section of the settings' })
    fireEvent.change(list, { target: { value: 'checks' } })
    expect(await screen.findByLabelText('Measurements per round')).toBeTruthy()
  })

  it('keeps a change while another section is open and marks where it is', async () => {
    open()
    fireEvent.input(await screen.findByLabelText('Step'), { target: { value: '45' } })
    const nav = screen.getByRole('navigation', { name: 'Sections of the settings' })
    fireEvent.click(within(nav).getByRole('link', { name: 'Server' }))
    await screen.findByLabelText('Address of the web server')
    expect(screen.getByText('1 unsaved change')).toBeTruthy()
    expect(within(nav).getByRole('link', { name: /Measuring/ }).querySelector('[aria-label="Not saved yet"]')).toBeTruthy()
  })

  it('searches through every section', async () => {
    open()
    await screen.findByLabelText('Step')
    fireEvent.input(screen.getByRole('searchbox', { name: 'Find a setting' }), { target: { value: 'server.listen' } })
    expect(await screen.findByLabelText('Address of the web server')).toBeTruthy()
    expect(screen.queryByLabelText('Step')).toBeNull()
  })
})

describe('a number that does not fit', () => {
  it('is named when the field is left, and is not sent', async () => {
    open()
    const field = await screen.findByLabelText('Step')
    fireEvent.input(field, { target: { value: '9999' } })
    expect(screen.queryByText(/outside the range/)).toBeNull() // still typing
    fireEvent.blur(field)
    expect(await screen.findByText('9999 s is outside the range of "Step". Enter a whole number from 1 to 3600 s.')).toBeTruthy()
    expect(field.getAttribute('aria-invalid')).toBe('true')
    fireEvent.click(screen.getByRole('button', { name: 'Save changes' }))
    expect(await screen.findByText('0 saved, 1 not saved. The fields with a message say why.')).toBeTruthy()
    expect(vi.mocked(globalThis.fetch).mock.calls.filter(([, init]) => init?.method === 'PUT')).toHaveLength(0)
    fireEvent.input(field, { target: { value: '60' } })
    expect(screen.queryByText(/outside the range/)).toBeNull()
  })
})

describe('the activity log', () => {
  const entry = (id: number, over: object = {}) => ({ id, at: '2026-12-27T10:00:00Z', action: 'setting_changed', title: 'Setting changed', user: 'admin', client: '192.0.2.7', subject: 'check.step_seconds', detail: '30 → 60', ...over })
  it('names who changed what, and shows older entries on demand', async () => {
    history.replaceState(null, '', '/settings?section=access')
    serve({ checks: [], respond: (c) => {
      if (/\/settings$/.test(c.url)) return json({ settings, problems: [] })
      if (/\/audit\?before=8$/.test(c.url)) return json({ events: [entry(3, { title: 'Sign-in failed', user: '', subject: '', detail: '' })], more: false })
      if (/\/audit$/.test(c.url)) return json({ events: [entry(9), entry(8)], more: true })
      return undefined
    } })
    render(<App />)
    expect(await screen.findByRole('heading', { name: 'Activity log' })).toBeTruthy()
    expect(await screen.findAllByText('30 → 60')).toHaveLength(2)
    expect(screen.getAllByText('192.0.2.7')).toHaveLength(2)
    fireEvent.click(screen.getByRole('button', { name: 'Show older entries' }))
    expect(await screen.findByText('Unknown name')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Show older entries' })).toBeNull()
  })
})

describe('unsaved settings', () => {
  const change = async () => {
    open()
    fireEvent.input(await screen.findByLabelText('Step'), { target: { value: '45' } })
    await screen.findByText('1 unsaved change')
  }

  it('asks before another page opens, and stays with the changes on no', async () => {
    await change()
    fireEvent.click(screen.getByRole('link', { name: 'Trash' }))
    expect(await screen.findByRole('heading', { name: 'Leave the settings without saving?' })).toBeTruthy()
    await answer(false)
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(location.pathname).toBe('/settings')
    expect((screen.getByLabelText('Step') as HTMLInputElement).value).toBe('45')
  })

  it('opens the other page on yes', async () => {
    await change()
    fireEvent.click(screen.getByRole('link', { name: 'Trash' }))
    await screen.findByRole('heading', { name: 'Leave the settings without saving?' })
    await answer(true)
    await waitFor(() => expect(location.pathname).toBe('/trash'))
  })

  it('asks when the back button of the browser leaves the page, and stays with the changes on no', async () => {
    await change()
    history.back()
    expect(await screen.findByRole('heading', { name: 'Leave the settings without saving?' })).toBeTruthy()
    expect(location.pathname).toBe('/settings')
    await answer(false)
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect((screen.getByLabelText('Step') as HTMLInputElement).value).toBe('45')
  })

  it('goes back on yes', async () => {
    await change()
    history.back()
    await screen.findByRole('heading', { name: 'Leave the settings without saving?' })
    await answer(true)
    await waitFor(() => expect(location.pathname).toBe('/'))
    expect(await screen.findByRole('heading', { level: 1, name: 'Overview' })).toBeTruthy()
  })

  it('lets the browser ask before the tab closes', async () => {
    await change()
    const leaving = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(leaving)
    expect(leaving.defaultPrevented).toBe(true)
  })

  it('asks nothing while nothing was changed', async () => {
    open()
    await screen.findByLabelText('Step')
    const leaving = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(leaving)
    expect(leaving.defaultPrevented).toBe(false)
    fireEvent.click(screen.getByRole('link', { name: 'Trash' }))
    await waitFor(() => expect(location.pathname).toBe('/trash'))
    expect(screen.queryByRole('dialog')).toBeNull()
  })
})
