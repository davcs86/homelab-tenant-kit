# @hom3lab/tenant-kit-server

The SvelteKit server side of a tenant-kit tenant UI: it is the only code that talks to the tenant's API on behalf of
a browser. Server-only: it exports nothing under a browser condition and imports `$app/server`, so SvelteKit
refuses to bundle it into client code.

Plain Node (a unit test outside SvelteKit, a script) cannot load that entry. `@hom3lab/tenant-kit-server/core`
exports the parts that need no SvelteKit, the same functions as the main entry: `refusalOf` and `Refusal`,
`deviceLabel`, the `google.rpc` detail schemas and the `tenantkit_users` permission names.

## Setup

The package must be bundled into the server build, so `$app/server` resolves:

```js
// vite.config.js
export default defineConfig({
	plugins: [sveltekit({ adapter: adapter() })],
	ssr: { noExternal: ['@hom3lab/tenant-kit-server'] }
});
```

```ts
// src/hooks.server.ts
import * as privateEnv from '$app/env/private';
import { sequence } from '@sveltejs/kit/hooks';
import { createApiClient, loadEnv, originGuard, sessionHandle } from '@hom3lab/tenant-kit-server';

const env = loadEnv<{ apiBaseUrl: string; internalApiToken: string; origin: string }>(
	{
		apiBaseUrl: { name: 'API_BASE_URL', parse: String },
		internalApiToken: { name: 'INTERNAL_API_TOKEN', parse: String },
		origin: { name: 'ORIGIN', parse: String }
	},
	privateEnv
);
export const api = createApiClient({
	baseUrl: env.apiBaseUrl,
	internalToken: env.internalApiToken,
	appName: 'reports'
});
export const handle = sequence(originGuard(env.origin), sessionHandle(api));
```

## Exports

| Export                                                         | What it does                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| -------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `loadEnv(spec, env)`                                           | Reads the variables `spec` declares; an empty variable is unset; the error names every missing or refused variable, never a value                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `originGuard(origin)`                                          | `handle`: 400 for a foreign `Origin`, or a foreign or missing `Referer` on a non-GET request without `Origin`                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `sessionCookie`                                                | `name(appName)`, `set(cookies, token, expiresAt, appName)`, `read(cookies, appName)`, `clear(cookies, appName)`: `__Host-<appName>_session` (a value that is not a session token reads as none), `HttpOnly`, `Secure`, `SameSite=Lax`, `Path=/`, expiring with the API's session                                                                                                                                                                                                                                                                                    |
| `createApiClient({ baseUrl, internalToken, appName, fetch? })` | Connect clients (`session`, `admin`, `accessTokens`, `service(desc)`) that send `Authorization: Bearer <internalToken>`; `forRequest(event)` adds `X-Session-Token` and `X-Client-Address`; `forService(event)` adds `X-Client-Address` only, for `SignIn` and `SignOut`; calls time out after 5 s                                                                                                                                                                                                                                                                  |
| `api.anonymous()`                                              | `{ service(desc) }` clients that send no `Authorization`, `X-Session-Token` or `X-Client-Address`: the API sees an anonymous caller, so only `public` methods answer. A page in `ui.public_paths` uses nothing else; throttle it with the manifest's `rate_limits`                                                                                                                                                                                                                                                                                                  |
| `auth.signIn`, `auth.signOut`, `auth.currentUser`              | Sign in (sets the cookie; a refusal throws `toHttpError`'s answer, 401 or 429 by status), sign out (clears the cookie even when the API is down), the signed-in user or `null` (an unreachable API is a 503 that keeps the cookie)                                                                                                                                                                                                                                                                                                                                  |
| `sessionHandle(api)`                                           | `handle`: `event.locals.user` is a promise of the user, asked of the API once, on first use; an action sent from a page that was rendered for somebody else is refused with 409 (see below)                                                                                                                                                                                                                                                                                                                                                                         |
| `healthRoutes(api)`                                            | `healthz` (the UI is up) and `healthzApi` (the API's `/healthz` answers 200) request handlers                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `toHttpError(err)`                                             | The SvelteKit error for a failed call: 400, 401, 403, 404, 409 (exists, precondition, an `Idempotency-Key` used again with other values), 423 (two calls with one key at once: make the same call once more), 429, 503 (unavailable, or no connection was made), 504 (the time limit, or the connection broke before the answer: whether it was done is not known) or 500, with a fixed message                                                                                                                                                                     |
| `lastManagerRefused(err)`                                      | Whether a failed call is the API refusing a change that would leave no enabled user able to manage users                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| `refusalOf(err)`                                               | The API's refusal (`rpc.Refuse`): `{ code, name, field?, retryAfterSeconds?, quota? }`, from its message and first google.rpc `BadRequest`, `RetryInfo` (seconds, rounded up) and `QuotaFailure`, else `undefined`; with `BadRequestSchema`, `RetryInfoSchema`, `QuotaFailureSchema`                                                                                                                                                                                                                                                                                |
| `offlineRoutes({ api, services, replay })`                     | `identity` (GET: 401 without a session, else `{ userId, username, permissions, sessionExpiresAt, sliding }`) and `outbox` (POST `{ v: 1, entries }`, at most 50: each entry is replayed through the session's own client with `Idempotency-Key: <id>`; answers `{ results }` aligned with `entries`, 401 `{ results }` on `unauthenticated`, 409 `wrong_user` or `reload_needed`, 400 for a malformed batch) request handlers. `services` are the descriptors and `replay` the generated `replayProcedures`; a method outside `replay` is `refused: not_replayable` |
| `deviceLabel(userAgent)`                                       | A coarse name for a session list from a user agent ("Firefox on Windows"), from a closed set of words: never the agent's own text                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `createOidcFlow(config)`                                       | Single sign-on as an OpenID Connect relying party (see below): `start(event, purpose, returnTo?)`, `callback(event, api)` and `claims(event, name)`                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `safeReturnTo(value, origin, fallback?)`                       | `value` if it is a path on `origin` (not under `/auth/`), else `fallback`: never a full, protocol-relative or backslash URL                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `checkIssuer(issuer)`                                          | Throws unless the issuer is https (http only on a loopback host) with no trailing slash, query or fragment                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `PermTenantkitUsersRead`, `PermTenantkitUsersManage`           | The kit's user-administration permissions                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |

## Single sign-on

`createOidcFlow({ issuer, clientId, clientSecret, origin, appName, sealKey, scopes? })` is the UI server's relying
party: authorization code flow with PKCE (S256), `state` and `nonce`, redirect URI exactly `<origin>/auth/callback`.

- `start(event, 'login' | 'link', returnTo?)` sets `__Host-<appName>_oidc` (AES-256-GCM sealed under a key derived
  from `sealKey`, `Path=/`, no `Domain`, `HttpOnly`, `Secure`, `SameSite=Lax`, 600 s) and returns the provider's authorization
  URL, or null when the provider cannot be reached. `link` needs a session, binds the transaction to it, and asks
  for a fresh sign-in (`prompt=login`, `max_age=1`). `returnTo` passes through `safeReturnTo`.
- `callback(event, api)` clears and spends the transaction (single use, in this process), checks `state`, exchanges
  the code (`client_secret_basic`, the PKCE verifier) and verifies the ID token: RS256 only, a key from the
  provider's JWKS on the issuer's own origin (refetched once older than 300 s, failing closed; an unknown `kid`
  refetches at most once a minute), `iss`, `aud`, `azp` (required when `aud` lists several), `exp`, `iat`, `nbf`,
  `nonce`, and for a link a numeric `auth_time` no earlier than the link's start (less 30 s) and not in the future:
  the request carried `max_age`, so its absence refuses the link. A sign-in does not check `auth_time`. Groups come from the ID token's `groups`, else from userinfo,
  whose `sub` must be the ID token's. It then calls the API's service-only `CreateOIDCSession` (with the bound
  session's token for a link), sets the new session cookie, and returns `{ ok, purpose, to }` or a `reason`:
  `link_required`, `no_access`, `already_linked`, `last_manager`, `session_ended`, `unavailable`, `no_groups` (neither
  the ID token nor userinfo carried `groups`, or only `null`: the person's roles are unknown, so the API is not
  asked, since its repeated `groups` field cannot tell absent from empty; an empty list is passed on), `retry` (the
  transaction is missing, expired, already spent or another one's: a second tab's start replaces the first's, and a
  stray navigation to the callback spends a pending one; both fail closed and the person starts again) or `failed`.
  Every refusal logs one line with an enumerated code only.
- A tenant purpose, `start(event, { tenant: name }, returnTo)` (spec 2026-12-09 G26), is how a tenant page, an SSO
  invitation's say, has the person prove who they are without signing in. `name` is 1 to 32 of `a-z`, `0-9` and `-`,
  starting with a letter. `returnTo` is required: a same-origin path, not under `/auth/`, whose path a cookie's `Path`
  can name (no `;` or `,`); otherwise `start` returns null. The provider is asked for a fresh sign-in as for a link,
  and `auth_time` is checked as for a link. The callback asks the API nothing and sets no session: it seals
  `{ iss, sub, preferred_username, groups, auth_time }` (under a key derived from `sealKey` for claims only, so a
  transaction cookie never opens as claims) into `__Secure-<appName>_sso_<name>` (`Path=` the return path, `HttpOnly`,
  `Secure`, `SameSite=Lax`, 300 s) and returns `{ ok: true, purpose, to: returnTo }`. A refusal returns its `reason`
  with `to`, the return path with `sso=<reason>` added, so the callback route sends the person back to the tenant's
  page. Claims that do not fit one cookie are refused (`failed`), never cut.
- `claims(event, name)`, on the return path, clears the cookie and returns the claims, or null when it is absent,
  expired, sealed for another purpose or path, tampered with, or already opened. The page hands them to its own
  service-only RPC, which decides (`useradmin.Admin.AdmitTx` and `session.Manager.CreateTx` in one transaction).

Security notes:

- Single use of a transaction is remembered in this process's memory only. After a restart, or across several UI
  processes, a replayed callback inside the cookie's 600 s is stopped only by the provider's one-time code and the
  PKCE verifier, not by the relying party.
- A tenant purpose's claims open once per value **in this process's memory**, as a transaction's single use: the
  cookie is cleared at its first opening and its id spent. A client that kept the value can replay it within its
  300 s to another UI process, or after a restart, and get the same claims again: the claims of the person who signed
  in at the provider, for the same page. They are proof of identity, not permission: the tenant's RPC must spend
  what the page redeems (an invitation's token) atomically, in the transaction that admits the person. That spend is
  the replay guard.
- The session and transaction cookies use the `__Host-` prefix, so a sibling subdomain cannot plant or overwrite them. They were
  `__Secure-`: after upgrading, every existing session ends once, since the old cookie is no longer read.

Discovery, every endpoint and the keys must be on the issuer's origin; plain http is accepted only for a loopback
issuer, which only tests use.

## `event.locals.user`

`sessionHandle` defines `event.locals.user` as a read-only getter: a `Promise<User | null>`, asked of the API once,
on first use. The package declares it in `App.Locals`; a tenant's `app.d.ts` must not redeclare `user` with another
type.

## Whose page an action was sent from

The app's layout gives its pages `tenantkitPerson: api.person.mark(user.id)`, and tenant-kit-ui sends that mark back
with each action, as `tk-person` in the address. `sessionHandle` takes it off the address and, when it is not the
signed-in person's, answers 409 before the action runs. The mark is an HMAC of the id under a random salt, keyed from
the internal token: an access log with it names nobody, and two of them do not show that they are one person's. A POST
without a mark is handled as before.

## Tests

From `ui/`:

```sh
pnpm install --frozen-lockfile
pnpm check && pnpm lint && pnpm test
```

The tests run against an in-process stub of the API's `SessionService` and a few `AdminService` and `AccessTokenService` methods, and an in-process OpenID provider whose keys are generated per run.
