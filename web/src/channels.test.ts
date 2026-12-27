import { describe, expect, it } from 'vitest'
import { channelAddress, CHANNEL_SERVICES, initialValues } from './channels'

const build = (id: string, values: Record<string, string>) => {
  const s = CHANNEL_SERVICES.find((x) => x.id === id)!
  return channelAddress(s, { ...initialValues(s), ...values })
}

// internal/notify/examples_test.go checks that the library accepts addresses of this form.
describe('the address made from the fields of a service', () => {
  it.each([
    ['ntfy', { topic: 'my-alarms' }, 'ntfy://ntfy.sh/my-alarms'],
    ['ntfy', { server: 'http://10.0.0.5:8080', topic: 'a_b', user: 'me', password: 'p@ss:/?#' }, 'ntfy://me:p%40ss%3A%2F%3F%23@10.0.0.5:8080/a_b?disabletls=yes'],
    ['telegram', { token: '110201543:AAHd-x_y', chat: '-100123, @news' }, 'telegram://110201543:AAHd-x_y@telegram?chats=-100123,%40news'],
    ['mail', { server: 'mail.example.org', user: 'spng@example.org', password: 'a&b', from: 'spng@example.org', to: 'me@example.org, you+x@example.org' }, 'smtp://spng%40example.org:a%26b@mail.example.org:587/?from=spng@example.org&to=me@example.org,you%2Bx@example.org'],
    ['mattermost', { hook: 'https://chat.example.org/hooks/abc123' }, 'mattermost://chat.example.org/abc123'],
    ['gotify', { server: 'https://example.org/gotify/', token: 'AbC' }, 'gotify://example.org/gotify/AbC'],
    ['webhook', { url: 'https://example.org/hook?key=1' }, 'generic+https://example.org/hook?key=1'],
  ])('%s', (id, values, url) => {
    expect(build(id, values as Record<string, string>)).toEqual({ url, problems: {} })
  })
  it('names every field that is missing', () => {
    expect(Object.keys(build('mail', {}).problems)).toEqual(['server', 'from', 'to'])
    expect(build('mail', {}).url).toBe('')
  })
  it.each([
    ['mattermost', { hook: 'https://chat.example.org/team' }, 'hook', /hooks/],
    ['telegram', { token: 'abc', chat: '1' }, 'token', /BotFather/],
    ['mail', { server: 'mail.example.org', port: '70000', from: 'a@b.c', to: 'a@b.c' }, 'port', /65535/],
    ['mail', { server: 'mail.example.org:25', from: 'a@b.c', to: 'a@b.c' }, 'server', /own field/],
    ['mail', { server: 'mail.example.org', from: 'a@b.c', to: 'me' }, 'to', /email address/],
    ['webhook', { url: 'ftp://example.org' }, 'url', /https/],
    ['ntfy', { topic: 'two words' }, 'topic', /without spaces/],
    ['ntfy', { topic: 'x', password: 'secret' }, 'user', /user name/],
  ])('%s says what is wrong with a value', (id, values, field, text) => {
    const r = build(id, values as Record<string, string>)
    expect(r.url).toBe('')
    expect(r.problems[field]).toMatch(text)
  })
})
