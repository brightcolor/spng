// The guided part of the channel form: which fields a message service has and how they become the address of the
// channel. Values are encoded here, so a password may contain any character. Labels and texts go through t().

export interface ChannelField {
  id: string
  label: string
  type?: 'password' | 'number'
  placeholder?: string
  help?: string
  optional?: boolean
  /** The value the form starts with. */
  initial?: string
}

export type ChannelValues = Record<string, string>

export interface ChannelAddress {
  url: string
  /** What is missing or wrong, by field; the address is empty then. */
  problems: Record<string, string>
}

export interface ChannelService {
  id: string
  label: string
  intro: string
  fields: ChannelField[]
  build: (v: ChannelValues) => string
}

/** A field whose value cannot become part of an address; the message says what to enter. */
class FieldProblem extends Error {
  constructor(readonly field: string, message: string) { super(message) }
}

const enc = encodeURIComponent
/** An email address keeps its @ readable. */
const mail = (s: string) => enc(s.trim()).replace(/%40/g, '@').replace(/%2C/gi, ',')

/** Host with port, the path and whether the server speaks plain HTTP; a name without a scheme means HTTPS. */
function server(field: string, text: string): { host: string; path: string; plain: boolean } {
  const s = text.trim()
  let u: URL
  try { u = new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(s) ? s : `https://${s}`) } catch { throw new FieldProblem(field, 'This is no server address. Enter a name such as example.org, with the port behind a colon if it needs one.') }
  if (u.protocol !== 'https:' && u.protocol !== 'http:') throw new FieldProblem(field, 'Enter a web address that starts with https:// or http://.')
  return { host: u.host, path: u.pathname.replace(/\/+$/, ''), plain: u.protocol === 'http:' }
}
const over = (plain: boolean) => (plain ? '?disabletls=yes' : '')

export const CHANNEL_SERVICES: ChannelService[] = [
  {
    id: 'ntfy', label: 'ntfy', intro: 'Messages on your phone through the app ntfy. Subscribe to the same topic there.',
    fields: [
      { id: 'server', label: 'Server', initial: 'ntfy.sh', placeholder: 'ntfy.sh' },
      { id: 'topic', label: 'Topic', placeholder: 'my-alarms-7f3k', help: 'On the public server everyone who knows the topic can read it, so choose a name nobody guesses.' },
      { id: 'user', label: 'User name', optional: true },
      { id: 'password', label: 'Password', type: 'password', optional: true },
    ],
    build: (v) => {
      if (!/^[\w-]{1,64}$/.test(v.topic!)) throw new FieldProblem('topic', 'A topic has up to 64 letters, digits, underscores and dashes, without spaces.')
      const s = server('server', v.server!)
      const user = v.user ? `${enc(v.user)}${v.password ? `:${enc(v.password)}` : ''}@` : ''
      return `ntfy://${user}${s.host}/${enc(v.topic!)}${over(s.plain)}`
    },
  },
  {
    id: 'telegram', label: 'Telegram', intro: 'Messages from a Telegram bot. Create the bot with @BotFather and write to it once.',
    fields: [
      { id: 'token', label: 'Token of the bot', type: 'password', help: 'BotFather shows it after the bot is created, for example 110201543:AAHd…' },
      { id: 'chat', label: 'Chat ID', placeholder: '123456789', help: 'The number of the chat, or @name of a public channel. Separate several with commas.' },
    ],
    build: (v) => {
      const at = v.token!.indexOf(':')
      if (at < 1 || at === v.token!.length - 1) throw new FieldProblem('token', 'The token of a bot has a number, a colon and a longer text behind it. Copy it as a whole from BotFather.')
      return `telegram://${enc(v.token!.slice(0, at))}:${enc(v.token!.slice(at + 1))}@telegram?chats=${v.chat!.split(',').map((c) => enc(c.trim())).filter(Boolean).join(',')}`
    },
  },
  {
    id: 'mail', label: 'Email', intro: 'An email for every alarm, sent through your mail server.',
    fields: [
      { id: 'server', label: 'Mail server', placeholder: 'mail.example.org' },
      { id: 'port', label: 'Port', type: 'number', initial: '587' },
      { id: 'user', label: 'User name', optional: true, placeholder: 'spng@example.org' },
      { id: 'password', label: 'Password', type: 'password', optional: true },
      { id: 'from', label: 'Sender', placeholder: 'spng@example.org' },
      { id: 'to', label: 'Recipient', placeholder: 'me@example.org', help: 'Separate several addresses with commas. If a message is missing, look in the spam or junk folder.' },
    ],
    build: (v) => {
      const port = Number(v.port)
      if (!Number.isInteger(port) || port < 1 || port > 65535) throw new FieldProblem('port', 'Enter a port from 1 to 65535; mail servers usually use 587 or 465.')
      const s = server('server', v.server!)
      if (s.host.replace(/^\[.*\]/, '').includes(':')) throw new FieldProblem('server', 'Enter the name of the server alone; the port has its own field.')
      for (const id of ['from', 'to']) if (!v[id]!.includes('@')) throw new FieldProblem(id, 'Enter an email address such as me@example.org.')
      const user = v.user ? `${enc(v.user)}${v.password ? `:${enc(v.password)}` : ''}@` : ''
      return `smtp://${user}${s.host}:${port}/?from=${mail(v.from!)}&to=${v.to!.split(',').map(mail).filter(Boolean).join(',')}`
    },
  },
  {
    id: 'mattermost', label: 'Mattermost', intro: 'Messages in a Mattermost channel through an incoming webhook.',
    fields: [{ id: 'hook', label: 'Webhook address', type: 'password', help: 'Mattermost shows it when the incoming webhook is created, for example https://chat.example.org/hooks/…' }],
    build: (v) => {
      const s = server('hook', v.hook!)
      const token = /^\/hooks\/([^/]+)$/.exec(s.path)?.[1]
      if (!token) throw new FieldProblem('hook', 'This is no webhook address of Mattermost. It looks like https://chat.example.org/hooks/… and is copied as a whole.')
      return `mattermost://${s.host}/${token}${over(s.plain)}`
    },
  },
  {
    id: 'gotify', label: 'Gotify', intro: 'Messages through your own Gotify server.',
    fields: [
      { id: 'server', label: 'Server', placeholder: 'https://gotify.example.org' },
      { id: 'token', label: 'Token of the application', type: 'password', help: 'Create an application in Gotify; its token is shown there.' },
    ],
    build: (v) => {
      const s = server('server', v.server!)
      return `gotify://${s.host}${s.path}/${enc(v.token!)}${over(s.plain)}`
    },
  },
  {
    id: 'webhook', label: 'Webhook', intro: 'A request to an address of your choice; the message is the body of the request.',
    fields: [{ id: 'url', label: 'Web address', placeholder: 'https://example.org/hook' }],
    build: (v) => {
      server('url', v.url!)
      return `generic+${/^https?:\/\//i.test(v.url!) ? v.url! : `https://${v.url!}`}`
    },
  },
]

/** The values a service starts with. */
export function initialValues(service: ChannelService): ChannelValues {
  return Object.fromEntries(service.fields.map((f) => [f.id, f.initial ?? '']))
}

/** The address of the channel, or what still has to be entered. */
export function channelAddress(service: ChannelService, values: ChannelValues): ChannelAddress {
  const v: ChannelValues = {}
  const problems: Record<string, string> = {}
  for (const f of service.fields) {
    v[f.id] = f.type === 'password' && f.id === 'password' ? values[f.id] ?? '' : (values[f.id] ?? '').trim()
    if (!v[f.id] && !f.optional) problems[f.id] = 'Fill in this field.'
  }
  if (v.password && !v.user && service.fields.some((f) => f.id === 'user')) problems.user = 'A password needs the user name it belongs to.'
  if (Object.keys(problems).length) return { url: '', problems }
  try {
    return { url: service.build(v), problems: {} }
  } catch (e) {
    if (e instanceof FieldProblem) return { url: '', problems: { [e.field]: e.message } }
    throw e
  }
}
