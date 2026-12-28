import { cleanup, render, screen, within } from '@testing-library/preact'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import type { Check, Target } from './api'
import { satelliteLabel, satellitesBelow, satellitesOfHost, worstSatellite } from './satelliteMarks'
import { ping, prepare, serve } from './test-api'

const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })

const targets = [
  { id: 1, parentId: 0, kind: 'folder', name: 'Branch', address: '' },
  { id: 2, parentId: 1, kind: 'host', name: 'router', address: '192.0.2.1' },
  { id: 3, parentId: 0, kind: 'host', name: 'core', address: '192.0.2.2' },
] as Target[]

const place = (pathId: number, name: string, kind: 'server' | 'agent', satellite?: string, enabled = true) => ({ pathId, name, kind, satellite, checkId: 100 + pathId, enabled })

/** A ping of host 2 measured by the satellite Office in the given state, and a ping of host 3 the server measures. */
const checksWith = (satellite: string): Check[] => [
  { ...ping, paths: [place(3, 'Office', 'agent', satellite)] },
  { ...ping, id: 9, targetId: 3, paths: [place(1, 'Server', 'server')] },
] as unknown as Check[]

function open(path: string, satellite = 'connected') {
  prepare(path)
  serve({
    checks: checksWith(satellite) as unknown as Array<Record<string, unknown>>,
    respond: (c) => {
      if (c.method === 'GET' && /\/api\/v1\/targets$/.test(c.url)) return json({ targets, checks: checksWith(satellite) })
      if (c.method === 'GET' && /\/api\/v1\/paths$/.test(c.url)) return json({ paths: [], groups: [] })
      return undefined
    },
  })
  render(<App />)
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  history.pushState(null, '', '/')
})

describe('which satellites measure a host', () => {
  it('lists the satellites of a host by name and leaves the server out', () => {
    const checks = [
      { ...ping, paths: [place(1, 'Server', 'server'), place(4, 'Shop', 'agent', 'offline'), place(3, 'Office', 'agent', 'connected')] },
    ] as unknown as Check[]
    expect(satellitesOfHost(checks, 2)).toEqual([{ pathId: 3, name: 'Office', state: 'connected' }, { pathId: 4, name: 'Shop', state: 'offline' }])
    expect(satellitesOfHost(checks, 3)).toEqual([])
  })

  it('counts a satellite once and skips checks and places that are switched off', () => {
    const checks = [
      { ...ping, paths: [place(3, 'Office', 'agent', 'connected')] },
      { ...ping, id: 8, paths: [place(3, 'Office', 'agent', 'connected'), place(4, 'Shop', 'agent', 'connected', false)] },
      { ...ping, id: 9, enabled: false, paths: [place(5, 'Depot', 'agent', 'connected')] },
    ] as unknown as Check[]
    expect(satellitesOfHost(checks, 2).map((m) => m.name)).toEqual(['Office'])
  })

  it('collects the satellites of every host below a folder', () => {
    expect(satellitesBelow(targets, checksWith('waiting'), 1)).toEqual([{ pathId: 3, name: 'Office', state: 'waiting' }])
    expect(satellitesBelow(targets, checksWith('waiting'), 0).length).toBe(1)
  })

  it('shows the state that needs a look most when several satellites measure', () => {
    const marks = [{ pathId: 3, name: 'Office', state: 'connected' as const }, { pathId: 4, name: 'Shop', state: 'offline' as const }]
    expect(worstSatellite(marks)).toBe('offline')
    expect(satelliteLabel(marks)).toBe('Measured by the satellites Office (connected), Shop (offline)')
  })

  it('stays quiet for a server that names the kind of a place and no state', () => {
    const checks = [{ ...ping, paths: [place(3, 'Office', 'agent')] }] as unknown as Check[]
    expect(satellitesOfHost(checks, 2)).toEqual([{ pathId: 3, name: 'Office', state: 'connected' }])
  })
})

describe('the mark of a satellite in the interface', () => {
  it('marks the host and its folder in the tree and leaves a host of the server unmarked', async () => {
    open('/targets/3')
    const tree = await screen.findByRole('navigation', { name: 'Monitored hosts' })
    const host = within(tree).getByRole('link', { name: /router/ })
    expect(within(host).getByRole('img', { name: 'Measured by the satellite Office (connected)' }).getAttribute('data-satellite')).toBe('connected')
    const folder = within(tree).getByRole('link', { name: /Branch/ })
    expect(within(folder).getByRole('img', { name: 'Hosts here are measured by the satellite Office (connected)' })).toBeTruthy()
    expect(within(within(tree).getByRole('link', { name: /core/ })).queryByRole('img', { name: /satellite/ })).toBeNull()
  })

  it('shows a silent satellite with its own mark', async () => {
    open('/targets/3', 'offline')
    const tree = await screen.findByRole('navigation', { name: 'Monitored hosts' })
    const mark = within(within(tree).getByRole('link', { name: /router/ })).getByRole('img', { name: 'Measured by the satellite Office (offline)' })
    expect(mark.getAttribute('data-satellite')).toBe('offline')
  })

  it('names the satellite in the header of the host and of the folder', async () => {
    open('/targets/2')
    const header = (await screen.findByRole('heading', { level: 1, name: 'router' })).closest('header')!
    expect(within(header).getByRole('img', { name: 'Measured by the satellite Office (connected)' }).textContent).toBe('Office')
    cleanup()
    open('/targets/1')
    const folder = (await screen.findByRole('heading', { level: 1, name: 'Branch' })).closest('header')!
    expect(within(folder).getByRole('img', { name: 'Hosts here are measured by the satellite Office (connected)' }).textContent).toBe('Office')
  })

  it('draws no mark in the header of a host the server measures', async () => {
    open('/targets/3')
    const header = (await screen.findByRole('heading', { level: 1, name: 'core' })).closest('header')!
    expect(within(header).queryByRole('img', { name: /satellite/ })).toBeNull()
  })
})
