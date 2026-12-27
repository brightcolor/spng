import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/preact'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from './App'
import { rankItems } from './palette'
import { ping, prepare, serve } from './test-api'

const items = [
  { id: 'a', text: 'Google DNS', hint: '8.8.8.8' },
  { id: 'b', text: 'GitHub', hint: 'github.com' },
  { id: 'c', text: 'Printer VLAN', hint: '198.51.100.7' },
  { id: 'd', text: 'Settings', hint: '' },
]

describe('rankItems', () => {
  it('keeps every item in order for an empty query', () => {
    expect(rankItems('', items).map((x) => x.id)).toEqual(['a', 'b', 'c', 'd'])
  })

  it('finds letters in order across words and ignores case', () => {
    expect(rankItems('gdns', items).map((x) => x.id)).toEqual(['a'])
  })

  it('puts a match at the start of a word before one inside a word', () => {
    expect(rankItems('git', items).map((x) => x.id)[0]).toBe('b')
    expect(rankItems('vlan', items).map((x) => x.id)).toEqual(['c'])
  })

  it('also searches the hint, such as the address', () => {
    expect(rankItems('198.51', items).map((x) => x.id)).toEqual(['c'])
  })

  it('finds letters in the middle of a word after those at its start', () => {
    const list = [{ text: 'Backup server' }, { text: 'Uplink' }, { text: 'Linux box' }]
    expect(rankItems('lin', list).map((x) => x.text)).toEqual(['Linux box', 'Uplink'])
  })

  it('ignores scattered letters and never abbreviates an address', () => {
    expect(rankItems('sat', [{ text: 'Site status' }, { text: 'Satellites' }]).map((x) => x.text)).toEqual(['Satellites'])
    expect(rankItems('12', [{ text: 'Router', hint: '10.0.0.2' }])).toEqual([])
  })

  it('needs every word that was typed', () => {
    expect(rankItems('core 10.1', [{ text: 'core switch', hint: '10.1.0.2' }, { text: 'core router', hint: '10.2.0.1' }]).map((x) => x.text)).toEqual(['core switch'])
  })

  it('drops items without a match', () => {
    expect(rankItems('zzz', items)).toEqual([])
  })
})

describe('command palette', () => {
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', '') }
    HTMLDialogElement.prototype.close = function () { this.removeAttribute('open') }
    prepare('/')
    serve({ checks: [ping] })
  })
  afterEach(() => { cleanup(); vi.restoreAllMocks(); vi.unstubAllGlobals(); history.pushState(null, '', '/') })

  it('opens with Ctrl K, finds a host by its address and opens it with Enter', async () => {
    render(<App />)
    await screen.findByRole('navigation', { name: 'Monitored hosts' })
    fireEvent.keyDown(document.body, { key: 'k', ctrlKey: true })
    const box = await screen.findByRole('combobox', { name: 'Search hosts, folders, pages and actions' })
    fireEvent.input(box, { target: { value: '192.0.2' } })
    const option = await screen.findByRole('option', { name: /router/ })
    expect(option.getAttribute('aria-selected')).toBe('true')
    fireEvent.keyDown(box, { key: 'Enter' })
    await waitFor(() => expect(location.pathname).toBe('/targets/2'))
    expect(screen.queryByRole('combobox')).toBeNull()
  })

  it('opens with / only when no field has the focus', async () => {
    render(<App />)
    const filter = await screen.findByRole('searchbox', { name: 'Filter hosts and folders' })
    fireEvent.keyDown(filter, { key: '/' })
    expect(screen.queryByRole('combobox')).toBeNull()
    fireEvent.keyDown(document.body, { key: '/' })
    expect(await screen.findByRole('combobox')).toBeTruthy()
  })
})
