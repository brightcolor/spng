import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/preact'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { prepare, serve } from './test-api'

const ping = { id: 7, targetId: 2, kind: 'icmp', stepSeconds: 30, enabled: true, label: 'Ping' }
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status })

beforeEach(() => prepare('/targets/2'))
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  history.pushState(null, '', '/')
})

describe('a host that moves to another address', () => {
  it('gets the new address in a form of its own', async () => {
    const calls = serve({ checks: [ping], respond: (c) => (c.method === 'PATCH' ? json({ target: { id: 2, parentId: 0, kind: 'host', name: 'router', address: c.body.address } }) : undefined) })
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'More actions for router' }))
    fireEvent.click(screen.getByRole('menuitem', { name: 'Change address' }))
    const field = await screen.findByLabelText('Address') as HTMLInputElement
    expect(field.value).toBe('192.0.2.1')
    fireEvent.input(field, { target: { value: ' 192.0.2.99 ' } })
    fireEvent.submit(field.closest('form') as HTMLFormElement)
    await waitFor(() => expect(calls.find((c) => c.method === 'PATCH')).toBeTruthy())
    const sent = calls.find((c) => c.method === 'PATCH')!
    expect(sent.url).toBe('/api/v1/targets/2')
    expect(sent.body).toEqual({ address: '192.0.2.99' })
  })

  it('has the change named below the graph', async () => {
    serve({ checks: [ping], respond: (c) => (/\/series\?/.test(c.url) ? json({ targetId: 2, checkId: 7, bucketSeconds: 30, from: '', to: '', points: [], lastError: '', addressChanges: [{ at: '2026-12-27T10:00:00Z', from: '192.0.2.1', to: '192.0.2.99' }] }) : undefined) })
    render(<App />)
    expect(await screen.findByText(/the address changed from 192\.0\.2\.1 to 192\.0\.2\.99\./)).toBeTruthy()
  })
})
