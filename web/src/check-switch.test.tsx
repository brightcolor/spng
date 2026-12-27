import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/preact'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'

class FakeResizeObserver { observe() {} disconnect() {} unobserve() {} }

beforeEach(() => {
  vi.stubGlobal('ResizeObserver', FakeResizeObserver)
  vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
  history.pushState(null, '', '/targets/2')
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  history.pushState(null, '', '/')
})

const at = '2026-12-14T10:00:00Z'
const path = (id: number, name: string, state: string) => ({ id, name, kind: id === 1 ? 'local' : 'satellite', status: { state, loss: state === 'down' ? 100 : 0, medianMs: 10, at, rounds: 3 } })
const check = (id: number, kind: string, state: string, paths = [path(1, 'Server', state)]) => ({ id, targetId: 2, kind, stepSeconds: 0, enabled: true, status: paths[0]!.status, paths })

function serve(checks: unknown[], places: unknown[] = [{ id: 1, name: 'Server' }], alarms: unknown[] = []) {
  const urls: string[] = []
  vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
    const url = String(input)
    urls.push(url)
    const map: Array<[RegExp, unknown]> = [
      [/\/status$/, { setupRequired: false, version: '1', language: 'en' }],
      [/\/session$/, { user: { id: 1, name: 'admin', role: 'admin' } }],
      [/\/targets$/, { targets: [{ id: 2, parentId: 0, kind: 'host', name: 'router', address: '192.0.2.1' }], checks }],
      [/\/settings$/, { settings: [], problems: [] }],
      [/\/health$/, { health: { checks: 1, maxParallel: 100, late: 0, skipping: 0, utilization: 0.1, problems: [] } }],
      [/\/alerts/, { active: alarms, events: [] }],
      [/\/traces/, { traces: [] }],
      [/\/paths$/, { paths: places, groups: [] }],
      [/\/series\?/, { targetId: 2, checkId: 7, bucketSeconds: 0, from: '', to: '', lastError: '', probe: { kind: 'icmp', count: 20, stepSeconds: 30 }, points: [{ at, sent: 20, loss: 0, median: 10, ranks: [9, 10, 11] }] }],
    ]
    const hit = map.find(([re]) => re.test(url))
    if (!hit) throw new TypeError(`unexpected request ${url}`)
    return new Response(JSON.stringify(hit[1]), { status: 200 })
  })
  return urls
}

describe('the checks above the graph', () => {
  it('shows every check with its state and draws the one that is chosen', async () => {
    const urls = serve([check(7, 'icmp', 'ok'), check(8, 'dns', 'down')])
    render(<App />)
    const group = await screen.findByRole('group', { name: 'Check in the graph' })
    const buttons = within(group).getAllByRole('button')
    expect(buttons.map((b) => b.getAttribute('aria-pressed'))).toEqual(['true', 'false'])
    expect(buttons[1]!.getAttribute('aria-label')).toMatch(/DNS.*: Down/i)
    fireEvent.click(buttons[1]!)
    await waitFor(() => expect(location.search).toContain('check=8'))
    await waitFor(() => expect(urls.some((u) => u.includes('/series?') && u.includes('8'))).toBe(true))
  })
  it('stays away with a single check', async () => {
    serve([check(7, 'icmp', 'ok')])
    render(<App />)
    await screen.findByText(/ICMP echo pings/)
    expect(screen.queryByRole('group', { name: 'Check in the graph' })).toBeNull()
  })
})

describe('the tab for the places', () => {
  const tabs = async () => (await within(await screen.findByRole('tablist', { name: 'Sections of router' })).findAllByRole('tab')).map((x) => x.textContent)
  it('stays away while the server is the only place', async () => {
    serve([check(7, 'icmp', 'ok')])
    render(<App />)
    await screen.findByText(/ICMP echo pings/)
    expect(await tabs()).not.toContain('Measured from')
  })
  it('comes with the second place, and an old link to it keeps working', async () => {
    serve([check(7, 'icmp', 'ok')], [{ id: 1, name: 'Server' }, { id: 2, name: 'Office' }])
    render(<App />)
    await waitFor(async () => expect(await tabs()).toContain('Measured from'))
    cleanup()
    vi.restoreAllMocks()
    serve([check(7, 'icmp', 'ok')])
    history.pushState(null, '', '/targets/2?tab=places')
    render(<App />)
    expect(await tabs()).toContain('Measured from')
  })
})

describe('an alarm on the page of its host', () => {
  it('names the rule and leads to it and to the newest path', async () => {
    serve([check(7, 'icmp', 'down')], undefined, [{ ruleId: 4, ruleName: 'Host is down', checkId: 7, targetId: 2, targetName: 'router', message: 'Loss on "router" is 100 %.', since: at }])
    render(<App />)
    expect((await screen.findByRole('link', { name: 'Open the rule' })).getAttribute('href')).toContain('/alerts?rule=4')
    expect(screen.getByRole('link', { name: 'Show the newest path trace' }).getAttribute('href')).toContain('tab=traces')
  })
})

describe('the menu of a phone', () => {
  it('takes the focus, rests the page behind it and gives the focus back on Escape', async () => {
    serve([check(7, 'icmp', 'ok')])
    render(<App />)
    await screen.findByText(/ICMP echo pings/) // the effects of the first render are done
    const button = await screen.findByRole('button', { name: 'Menu' })
    fireEvent.click(button)
    const drawer = document.getElementById('sidebar')!
    await waitFor(() => expect(drawer.contains(document.activeElement)).toBe(true))
    expect(button.closest('[inert]')).toBeTruthy()
    fireEvent.keyDown(document, { key: 'Escape' })
    await waitFor(() => expect(button.closest('[inert]')).toBeNull())
    expect(document.activeElement).toBe(button)
  })
})

describe('the keys and the mouse of the graph', () => {
  it('sit behind one button of the toolbar', async () => {
    serve([check(7, 'icmp', 'ok')])
    render(<App />)
    HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) { this.open = true }
    fireEvent.click(await screen.findByRole('button', { name: 'Mouse and keys of the graph' }))
    expect(await screen.findByText('Zoom into the dragged range')).toBeTruthy()
  })
})
