import { cleanup, render, screen, within } from '@testing-library/preact'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { ping, prepare, serve } from './test-api'

const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200 })
const server = { id: 1, name: 'Server', kind: 'server', sourceAddress: '', usage: 1 }

function open(reportsTo?: Record<string, unknown>) {
  serve({
    checks: [ping],
    respond: (c) => (c.method === 'GET' && /\/api\/v1\/paths$/.test(c.url) ? json({ paths: [server], groups: [], reportsTo }) : undefined),
  })
  render(<App />)
}

beforeEach(() => prepare('/satellites'))
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  history.pushState(null, '', '/')
})

describe('a server whose machine is a satellite of another server', () => {
  it('names the server it also measures for and the file that says so', async () => {
    open({ server: 'https://central.example.org', config: '/etc/spng/satellite.conf' })
    const notice = await screen.findByRole('region', { name: 'This machine as a satellite' })
    expect(within(notice).getByText(/delivers to https:\/\/central\.example\.org\./)).toBeTruthy()
    expect(within(notice).getByText('Configuration: /etc/spng/satellite.conf')).toBeTruthy()
  })

  it('says what is wrong with a file it cannot use', async () => {
    open({ config: '/etc/spng/satellite.conf', problem: 'The satellite configuration /etc/spng/satellite.conf names no server. Run spng satellite install again with --server and --token.' })
    expect(await screen.findByText(/names no server/)).toBeTruthy()
    expect(screen.queryByRole('region', { name: 'This machine as a satellite' })).toBeNull()
  })

  it('shows nothing on a machine without a satellite', async () => {
    open()
    await screen.findByRole('heading', { level: 1, name: 'Satellites' })
    await screen.findByRole('list', { name: 'Uplinks' })
    expect(screen.queryByRole('region', { name: 'This machine as a satellite' })).toBeNull()
  })
})
