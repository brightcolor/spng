# Account and activity log

## Changing the password

Open the account menu at the bottom of the sidebar, choose **Account** and then **Change password**. The form asks for
the current password, the new one and, with [two-step sign-in](two-step-sign-in.md), a code of the authenticator app
or a recovery code. The new password needs at least `auth.password_min_length` characters.

Afterwards every other session of the account ends; the browser you used stays signed in. Wrong entries count like a
failed sign-in, see [protection against guessing](two-step-sign-in.md#protection-against-guessing).

## Lost password

The operator of the server can set a new one:

```sh
spng password-reset admin
# in Docker:
docker exec <container> spng password-reset admin
```

The command prints a random password, unlocks the account and signs it out everywhere. Sign in with it and choose
your own on the page **Account**. Two-step sign-in stays as it was; [reset it
separately](two-step-sign-in.md#lost-the-phone-and-the-recovery-codes) when the app is lost too.

## Activity log

**Settings → Access and security** shows who did what: every sign-in and sign-out, every failed sign-in, locked
accounts and blocked addresses, changes of the password and of two-step sign-in, and every change to hosts, checks, rules, channels, places,
satellites, the trash and the settings. An entry names the time, the account, the address the request came from, the
thing and, for a setting, the old and the new value.

Three things stay out of it on purpose: passwords and tokens, the address of a notification channel, and the name
typed at a failed sign-in when no such account exists, because people type their password into that field by mistake.
Commands on the server such as `spng password-reset` appear with the account `operator`.

The same entries go to the log of the server as `Activity: …`, so a central log can keep them where nobody with access
to Smokeping-ng can remove them.

## Settings

| Setting | Default | Meaning |
| --- | --- | --- |
| `auth.password_min_length` | 12 | The shortest password a new account or a change accepts. |
| `audit.keep_days` | 365 | How long the activity log is kept. |
| `audit.max_entries` | 20000 | The most entries that are kept; the oldest go first, so a flood of failed sign-ins cannot fill the disk. |
| `audit.page_size` | 50 | How many entries the page and the API show at once. |

## API

| Call | What it does |
| --- | --- |
| `POST /api/v1/account/password` | `{"password": "current", "newPassword": "new", "code": "123456"}`; `code` only with two-step sign-in. Answers `204`. |
| `GET /api/v1/audit?limit=&before=` | `events` (newest first, with `id`, `at`, `action`, `title`, `user`, `client`, `subject`, `detail`) and `more`. `before` continues after the entry with that `id`. |
