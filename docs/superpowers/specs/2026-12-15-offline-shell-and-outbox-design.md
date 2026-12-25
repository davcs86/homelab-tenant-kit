# Offline shell and outbox for tenant UIs — design

Date: 2026-12-15. Status: approved by the owner 2026-12-16; re-based the same day onto kit `main` at `0843a0b`
(v1.4.1 plus the v1.4.2 work), after being written against v1.3.5 by mistake. What the re-base changed: § 9 (v1.4
already has `ui.public_paths`), § 3 (`WhoAmI` already returns the session's expiry), § 5's migration number, the
worker's place beside a tenant's own (§ 2), and the constraints below.

## Intent

A tenant is coming whose main screen must keep working with no connection: `trackstand`, a cycling tracker used on
trails, where a ride is recorded on the phone and uploaded when the network returns. The kit's UI cannot do that
today: every page is rendered by the UI server, the browser never reaches the API, and nothing in the kit caches the
app, stores data in the browser or makes a repeated write safe. The owner decided the offline machinery belongs in the
kit, opt-in, so later tenants get it too, and picked the "shell plus outbox" shape (Approaches, 2).

## Goals

- A tenant sets one key, `ui: {offline: true}`, and gets: its app loading with no network, a local store in the
  browser, and a queue of writes (the outbox) that reaches the API exactly once each, in order, whenever the network
  and a session allow.
- The kit's rule stays: the UI server is the only code that talks to the API on behalf of a browser.
- A queued write is never lost silently and never applied twice: not by a retry, a second tab, a crash between the
  API's commit and the browser's acknowledgement, or a session that ended while offline.
- A tenant without the key behaves as it does today. Its generated files change only in the kit-owned places this
  document names (the hooks' 401 rule, the chain's wiring in `main.go`, the generated tables, one kit migration),
  each listed with its reason in `testdata/v1.3.5/changes.yaml` as the regeneration test requires; `upgrade-from`
  stays green.
- A page a tenant makes reachable without a session (v1.4's `ui.public_paths`) can call the API without the UI
  server's own privilege (trackstand's shared-ride page; § 9).

## Non-goals

- Reading server data offline that the device never held. The local store holds what the tenant puts in it.
- Conflict resolution between devices. The outbox replays commands; the API decides. A tenant whose data two devices
  edit at once designs its own RPCs for that.
- The Background Sync, Periodic Sync and Push APIs. Chrome-only, absent from iOS web views; draining happens while
  the app is open.
- Server-to-browser sync (pulling changes). A tenant reads through its ordinary pages or its own RPCs.
- Native wrappers, and any promise about iOS browsers other than "degrades to online-only without a service worker".
- Turning the key on in a tenant that was generated without it. The owner asked for new tenants; `tenantkit
  upgrade` writes absent tenant-owned files only for files a later kit introduced (`go/scaffold/repo.go`), so a
  later switch would leave the kit-owned files importing tenant files that do not exist. `tenantkit check` and
  `upgrade` refuse the key when the tenant-owned offline files are absent, saying so. (My call; a `tenantkit add
  offline` can follow when an existing tenant needs it.)
- Encrypting the local store. It is as private as the browser profile (§ 8).

## Anti-goals

- A second way for a browser to authenticate to the API (browser-held tokens, CORS on the API).
- A cached page that shows one person's data to the next person on the device, or a stale page that looks current.
- A service worker update that reloads the page under the person (trackstand: mid-ride).
- An outbox whose failures are visible only in a console.

## Approaches

1. **Shell only.** Service worker, web manifest, an offline signed-in state; each tenant writes its own storage and
   sync. Smallest kit change; every tenant re-solves safe replay, the part that is easy to get wrong.
2. **Shell plus outbox (chosen by the owner).** The above, plus a browser library (local store and outbox), a
   kit-owned upload route on the UI server, and idempotent replay in the API's chain for RPCs the tenant marks.
   Larger release; the tenant supplies only data shapes and screens.
3. **A client-only part that calls the API directly.** Simplest offline model; needs browser-facing sessions, CORS and
   a second authentication path. Ruled out: it breaks the kit's one-caller rule.

## Constraints found in the kit

- Design principle 4 (`ui/design-system/DESIGN.md`): "Server is the source of truth, JavaScript is an enhancement",
  enforced by the `no-js` Playwright project. An offline screen cannot meet it. § 7 states the exception; **it is an
  owner decision this document asks for.**
- `hooks.server.ts` is kit-owned. Since v1.4 a tenant lists its own anonymous paths in `ui.public_paths`, and has
  three slots under `ui/src/lib/slots/` (`Layout.svelte`, `account.ts`, `handle.ts`), tenant-owned and written once.
- Since v1.4.2 `ui/tsconfig.json` leaves `src/service-worker` out, because a tenant may write its own worker (kit
  CI's `api-ui-local-sso-v14` overlay has one). Nothing in the kit provides a worker.
- Sessions are 12 h by default and configurable since v1.4 (`sessions`: `ttl`, `sliding`, per role); `WhoAmI`
  returns `expires_at` and `sliding`.
- Every Connect handler reads at most 1 MiB of a request (v1.4.2). The kit's transactional helpers take the
  transaction as `XxxTx(ctx, tx *sql.Tx, …)` (`go/acl`, `go/identity`).
- The regeneration test holds every kit-owned file to its v1.3.5 render except the differences
  `testdata/v1.3.5/changes.yaml` lists with a reason.
- The session cookie is `HttpOnly`: client code cannot tell who is signed in.
- The API client times out after 5 s per call. The platform's default request body limit is 64 KB
  (`body_limits.default`); a route may raise it with the manifest's `body_limit`.
- The cross product (416 configurations) covers parts, identity, store, grants, service auth, exposure and external
  accounts. Optional keys added since v1.0.0 (`bind`, `ui.user_screens`, …) are covered by the covering set instead
  (`go/scaffold/coverage_test.go`).
- The UI stack is SvelteKit 3.3.1, Svelte 5, adapter-node; generated message types already land in `ui/src/lib/gen`.

## Design

### 1. Configuration

`ui: {offline: true}` in `tenantkit.yaml`. Refused without the `ui` part. Unset or `false`: nothing below is
generated except § 5's migration and chain step, which every tenant carries and which do nothing without the header.

Templates live in a new set `go/scaffold/templates/ui-offline/`, with a kit-owned and a tenant-owned half. The key
is set when the tenant is generated (`tenantkit new`; Non-goals). `tenantkit check` fails until
`platform-tenant.yml` holds the entry of § 6.

### 2. Shell: service worker and manifest

Kit-owned `ui/src/service-worker/index.ts`, built and registered by SvelteKit. With the key the worker is the kit's:
`tenantkit check` refuses a tenant's own `src/service-worker.*`. A tenant that needs worker code of its own (push
messages, for one) writes it in a fourth slot, tenant-owned `ui/src/lib/slots/worker.ts`, which the kit's worker
imports after registering its own listeners; its default does nothing. A slot listener must not answer `fetch`.

- **Precache** on install: the build's immutable files and `static/`, in a cache named by the build version. Old
  caches are deleted on activate.
- **Offline routes.** Pages under the route group `ui/src/routes/(offline)/` are client-rendered (the kit-owned group
  layout sets `ssr = false`) and take no data from the server: `tenantkit check` refuses a `+page.server.ts`,
  `+layout.server.ts` or `+server.ts` under the group. For a navigation to one of them the worker tries the network
  for 3 s, then answers with the cached shell; the client router renders the route from the URL.
- **Every other navigation** goes to the network only. When it fails, the worker answers with a kit page: "You are
  offline", listing the offline routes (the kit's `/offline/sync`, then the group's entries in the tenant's `nav.ts`).
- **Reading the server from an offline page.** No server load, but a page may `fetch` the tenant's own JSON
  endpoints, which live outside the group under `/api/` (tenant-owned `+server.ts` files, session required). The
  kit's `signedIn` handle answers 401 there (and at `/offline/identity` and `/offline/outbox`; every other path,
  `/offline/sync` included, still redirects to `/login`), so client code can tell. The worker never
  caches them; what a page keeps, it puts in the local store.
- **Never cached:** any HTML but the shell, `__data.json`, any response to a request with a body, anything under
  `/offline/` (§ 3, § 4). The shell holds no person's data.
- **Updates.** A new worker waits. The shell shows "Update ready" (an action in the sync sheet, § 7); it activates on
  that tap or when every tab of the app has closed. The worker never calls `skipWaiting` on its own and never reloads
  a client.
- **No service worker** (unsupported, or registration refused): the app works online exactly as a tenant without the
  key; the local store and outbox still work while the page stays open. This is the stated degraded mode.

Kit-owned route `manifest.webmanifest`: `name` and `short_name` from the tenant's name (tenant-owned display strings
in `ui/src/lib/offline/app.ts`, written once), `display: standalone`, `start_url: /`, colours from the palette.
Icons are tenant-owned files under `ui/static/icons/` (192, 512, maskable 512), written once as placeholders.

### 3. Who is signed in, offline

Kit-owned `GET /offline/identity` (session required; without one it answers 401, as `/offline/outbox` and `/api/`
do; every other path, the `(offline)` pages included, redirects to `/login`) returns `{userId, username, permissions, sessionExpiresAt, sliding}`, the last two from `WhoAmI`'s existing
`expires_at` and `sliding`. The shell calls it on
every online start and stores the answer in the kit's own IndexedDB database. Offline, the shell and the offline
routes read that record.

- No record and no network: the offline routes show "Sign in needs a connection".
- The record is a display aid and a partition key, never an authority: every upload is authorized by the API.
- Local data is partitioned by user: one database per `(app, userId)`. Another person signing in on the device opens
  their own database and cannot reach the first one's through the UI.
- **The open store is the server-known user's.** The `(app)` layout's server load returns the session's user id, and
  the shell opens that user's database or none. The identity record stands in only when the server gave no answer
  (no network, a timeout, a 5xx), never against a user the server named to this document. A sign-in in the same
  document reopens the store for the person it names. When a server answer says the session is not the open
  store's user, the outbox ends, sends nothing more, and the page's handle on that database is closed; the first
  user's database is kept as it is. `/offline/identity` naming another user (asked when another tab announces its
  sign-in) loads the document again for that person. An upload answered `wrong_user` names nobody: the document is
  not loaded again, the identity record is removed if it is still the first user's (compared and deleted in one
  transaction; whether or not that succeeds, the record opens nothing in this document again), and the `(offline)`
  pages show "Sign in needs a connection" until the server names who is signed in. A page still holding the closed
  store is told "Someone else is signed in on this device." with Reload, not the "updated in another tab" sentence
  of a schema upgrade; the notice goes once a store is open for the right person.
- **Sign-out** (online): the outbox is drained first. Empty: that user's database and identity record are deleted.
  Not empty (uploads refused or failing): the person chooses "Sign out and keep N changes on this device" or "Stay".
  After "Sign out and keep" that user's database stays on the device and nobody is signed in (owner, 2026-12-25, kit
  1.11.0; before it the identity record stayed too, and the `(offline)` pages opened on it without a connection). What
  stayed opens again, and is sent, once that person signs in; until then nothing can be added without a connection.
  Each answer of the device's storage is waited for 3 s at most, so a sign-out always ends (kit 1.10.0): a read that
  comes later counts as one that failed, and the person is asked; a delete that comes later counts as one that failed,
  and the person is signed out. The layout hands the sign-out out as soon as the page runs, before the store is open or
  counted (kit 1.10.0): one pressed that early waits for the store, 3 s at most, and then asks as above.
  A store that does not open is asked about like one that cannot be read (kit 1.11.0). Once the form is posted a second
  press does nothing until the answer comes, 10 s at most (kit 1.11.0).
- **Nobody stays signed in on the device after a sign-out, whatever its storage does** (call, 2026-12-25, kit 1.11.0),
  also after "Sign out and keep" (owner, 2026-12-25): not when the person signed out though the store could not be read or
  did not open, nor when everything was sent and the store could not be deleted, nor when the server never named them to
  this device, which then still holds the record of whoever was here before. The database stays, and the `(offline)`
  pages show "Sign in needs a connection". The identity record is itself in IndexedDB, which can refuse too, so a
  sign-out first sets a mark in `localStorage`, `tk:<app>:signed-out`: `out:` and a random id, which names no person.
  While it says that, the record counts as nobody's. It becomes `in:` with the same id when the server has named who is
  signed in and that record is stored, not when the sign-in page opens. The id tells an identity that was asked for
  before a sign-out from one asked for after it, also once somebody else has signed in: the first is not stored, and
  the tab that asked opens no store. The mark is set anew as the page is left, when the session has ended: a second tab
  that asks in between brings nobody back. A sign-out whose page is still there after 10 s came to nothing, and leaving
  that page later sets no mark. Where `localStorage` is refused the sign-out goes on, and the delete of the record is
  all there is.
- **Session ended while offline or mid-drain** (the route answers 401): the outbox pauses in state `sign_in`, the
  sync status says so, and it resumes after a sign-in as the same `userId`. Entries of another user are never sent:
  each entry carries its `userId`, and the route refuses a batch whose entries do not match the session's user.
  `sign_in` ends only on `/offline/identity` naming the same user. The outbox asks it when it starts, on the `online`
  event and when the page becomes visible; a tab that is answered tells the others
  (`BroadcastChannel`, else they poll the identity record), and each of them asks for itself. A tab in `sign_in`
  gives up the drain lease, so a tab that is signed in drains.

### 4. Local store and outbox (browser)

A new subpath export of the existing package, `@hom3lab/tenant-kit-ui/offline` (no new npm package, no change to the
release pipeline; my call). Browser-only; it imports nothing from `tenant-kit-server`.

- `openStore({collections, version, migrate})`: a thin typed layer over IndexedDB for the current user's database.
  The tenant declares its collections (key path, indexes) in tenant-owned `ui/src/lib/offline/collections.ts`.
- `store.write(fn)`: one IndexedDB transaction in which the tenant changes its collections **and** enqueues outbox
  entries. A local change and the command that carries it to the server commit together or not at all.
- An entry: `{id, userId, method, body, createdAt, state, attempts, refusal?, group?}`. `group` is a tenant's tag
  for entries that belong together (trackstand: one ride). `outbox.entries({group})` lists them and
  `outbox.discard({group, states})` removes them in one transaction, so a tenant can offer one repair action for a
  whole group; the sync sheet shows a group as one row with a count. `id` is 128 random bits (the
  idempotency key). `method` is a fully qualified RPC name; `body` is the request as protobuf JSON, built from the
  generated schema so a field that does not exist fails at enqueue. An entry whose encoded size exceeds 48 KB is
  refused at enqueue (`too_large`): the tenant splits its data across entries.
- **Order.** Entries drain strictly in enqueue order, one batch in flight. A batch is up to 50 entries and 56 KB.
- **States.** `waiting` → `sent` (acknowledged; the entry is deleted), `refused` (the API said no for good; kept,
  shown to the person, skipped by the drain so it never blocks later entries) or `stuck`. An entry is `stuck` after
  5 consecutive `server_error` results (§ 5): it stays at the head and **blocks the queue**, because skipping it
  would send its dependents to an API that then refuses them for good. The sync sheet shows it with "Try again",
  "Discard" and "Copy details"; nothing is dropped without the person. Network failures, timeouts and
  `unavailable` never count toward `stuck`: an outage of any length loses nothing. The outbox as a whole is `idle`,
  `draining`, `offline`, `backing_off`, `sign_in` or `blocked`.
- **Triggers.** After an enqueue, on the `online` event, when the page becomes visible, and on a timer while entries
  wait: backoff from 2 s doubling to 5 min, with jitter, reset by a success.
- **One drainer.** The Web Locks API (`navigator.locks`) elects the draining tab; without it, a lease row in the
  kit's database with a 30 s expiry. Other tabs observe state through `BroadcastChannel`, else by polling the store.
- **Acknowledgement.** The route answers per entry (§ 5). The drainer deletes `applied` and `duplicate` entries,
  marks `refused` ones, and leaves the rest for the next attempt. A lost response is harmless: the retry gets
  `duplicate`.
- `outbox.onApplied(method, handler)`: the tenant's hook to reconcile local rows with the server's answer (for
  example, storing a server-assigned field). It runs in the transaction that deletes the entry. The answer of a
  `duplicate` is the stored one, so the hook cannot tell the two apart.

### 5. Replay: the upload route and the API

**Marking.** A new method option in `proto/tenantkit/auth/v1/options.proto`:

```proto
// The method may be replayed by a UI's outbox: with an Idempotency-Key, a repeat returns the first answer.
message Replay {}
extend google.protobuf.MethodOptions { Replay replay = 50003; }
```

Code generation refuses it on a streaming method and on one whose `access` is `public` or `service`.
`protoc-gen-tenantkit` sets `Replay: true` on the marked methods' entries in the generated `Methods` table
(`rpc.MethodAccess.Replay`) and lists their procedures in `permissions.gen.ts` as `replayProcedures` for the route.

**Route.** Kit-owned `POST /offline/outbox` on the UI server; session required, behind `originGuard` as every POST.
Body `{entries: [{id, userId, method, body, createdAt}]}`, at most 50 entries. For each, in order:

1. `userId` differs from the session's user → the whole batch is answered 409 `wrong_user`; nothing is called.
2. `method` not in the replay table → `refused: not_replayable`.
3. `createdAt` older than 89 days → `refused: expired` (the key table's retention, less a day; see below).
4. Otherwise call the API through `api.forRequest(event)` with header `Idempotency-Key: <id>` and classify:

| The API's answer | Entry result | Then |
|---|---|---|
| success, first time | `applied` + response JSON | next entry |
| success, key seen | `duplicate` + the stored response JSON | next entry |
| `unauthenticated` | — | answer 401 for the batch; earlier results stand |
| `unavailable`, `deadline_exceeded`, `aborted`, `resource_exhausted`, timeout | `retry` (+ retry-after seconds when the refusal has them) | stop; later entries are `not_attempted` |
| `internal`, `unknown`, `data_loss`, `unimplemented` | `server_error` (retried like `retry`; the fifth in a row makes the entry `stuck`, § 4) | stop; later entries are `not_attempted` |
| anything else (`invalid_argument`, `not_found`, `permission_denied`, `failed_precondition`, `already_exists`, …) | `refused` + the refusal's name and field | next entry |

The route holds no state and may be retried whole.

**API.** A step in `go/rpc`'s chain, after authorization, for calls that carry `Idempotency-Key`:

- Honoured only when the method has `MethodAccess.Replay` and the principal is a user authenticated by a session beside
  the internal token. Any other call carrying the header is refused (`idempotency_key_not_supported`): a caller that
  believes it is protected and is not would be worse than a refusal. The key must be 22–64 characters of
  `[A-Za-z0-9_-]`.
- Kit v1.5.1, owner decision 2026-12-17: a method marked `(tenantkit.auth.v1.own_idempotency_key)` reads the header
  itself (a tenant that already deduplicated on it in its own store, before v1.5.0). The chain passes it through
  untouched and never keys a replay row; `rpc.ReplayTx` there is a plain transaction. The mark is an explicit opt-in,
  so every other method keeps the refusal above, and code generation refuses it beside `replay`.
- Kit table `idempotency_keys(user_id, key, method, request_hash, response, created_at)`, primary key
  `(user_id, key)`; kit migration `0007_idempotency_keys.sql` in both dialects, applied for every tenant.
- Key present, same method and `request_hash` (SHA-256 of the request's deterministic protobuf encoding): the stored
  response is returned and the handler does not run. The log line carries `replayed: true`.
- Key present, different method or hash: refused `idempotency_key_reused` (`failed_precondition`).
- Key absent: the handler runs. **The key row and the handler's writes commit in one transaction**: the handler does
  its writes inside `rpc.ReplayTx(ctx, func(tx *sql.Tx) (proto.Message, error))` and returns what it returns. The
  helper opens the transaction on the store's writer, runs the function, inserts the key row with the returned
  response, commits, and hands the response back. The callback returns the response because the alternative, a
  transaction the chain commits after the handler returns, would deadlock SQLite's single writer connection the
  first time a handler touched `db.Writer()` (`go/store/store.go`). Store functions called inside therefore take the
  `*sql.Tx`. The chain gains the store (`rpc.WithReplay(db)`, wired in the kit-owned `main.go`). Only
  a success is stored; a refused call leaves nothing, so its retry runs again and is refused again.
- A replay-marked handler that returns success for a keyed call without having used `rpc.ReplayTx` fails the call
  with `internal` and one ERROR line naming the method: a programming error, caught by the tenant's first test of
  that method. Without a key the same handler runs as any other (`rpc.ReplayTx` is then a plain transaction), so a
  server-rendered form can call the same RPC.
- Two calls racing on one new key: the loser's insert violates the primary key, its transaction rolls back, and it
  answers `aborted`; the retry finds the row.
- A stored response is at most 64 KiB; a larger one fails the call (`internal`, ERROR line). Replayable RPCs return
  acknowledgements, not data sets.
- **Retention** 90 days, a kit constant. Rows older than that are deleted in the same statement pattern sessions use
  (on insert). The route's 89-day check on `createdAt` keeps an older entry from replaying as new; it trusts the
  device's clock, so a device whose clock was wrong by months when it queued a write can defeat it. Accepted, stated.

### 6. Platform manifest

`tenantkit add`/`check` require `body_limit: 64KB` or more on the UI's route in `platform-tenant.yml` when
`ui.offline` is on (the platform default already is 64 KB; the entry pins the contract the 56 KB batch relies on).
No new image, service, secret, volume or platform change; `platform-drift` is unaffected.

### 7. Design system

- **Principle 4 gains a stated exception (owner decision):** a screen under `(offline)` is client-rendered and needs
  JavaScript. With JavaScript off it shows one kit notice, "This screen needs JavaScript", and nothing else. Every
  screen outside the group keeps the rule, and so do the kit's own forms. What the API accepts is unchanged by where
  a command was queued.
- **Section 8.2 gains a second table for `(offline)` screens (owner decision):** today it says "Optimistic UI is not
  used for writes whose refusal is possible" and fixes the offline sentence as "No connection, so this wasn't
  saved". An outbox write is the opposite: saved on the device at once, sent later, possibly refused later. Proposed
  fixed wording, used only under the group: saved offline, "Saved on this phone. It will be sent when you're back
  online."; sent, no message (the sync status changes); refused later, "This couldn't be saved to your account:
  <the refusal's sentence>. It's kept here until you discard it."; stuck, "Something went wrong on our side and
  this hasn't been sent. Try again, or discard it." Screens outside the group keep 8.2 as it is.
- New component `SyncStatus` (`@hom3lab/tenant-kit-ui`), in the shell header only when `ui.offline` is on (the
  kit's layout hands it to the `Layout` slot, whose default, written at `tenantkit new`, places it): one word
  and a count, never colour alone (principle 2): "Synced", "N waiting", "Offline · N waiting", "Sign in to sync",
  "N not accepted". Its "Sign in" action can be deferred by the tenant (`deferSignIn`, with the tenant's
  sentence): a sign-in navigates away, which a screen in the middle of something (trackstand: a ride) must not.
- It opens the kit-owned **sync sheet** (`/offline/sync` is its page, inside the group): waiting entries (method's
  display name, age), refused entries with the refusal's words and two actions, "Discard" and "Copy details", and
  "Update ready" when a worker waits. Display names come from a tenant-owned map in `collections.ts`; a method
  without one shows its RPC name.
- `COMPONENTS.md`, `PATTERNS.md`, `VERIFICATION.md` and the `add-screen` skill gain the offline pattern; a new skill
  `add-offline-screen` covers a page under the group, a collection, a replay-marked RPC and their checks.

### 8. Security

- The browser gains no credential. Uploads ride the existing session cookie, origin check and per-call
  authorization; `X-Client-Address` is forwarded as for any request.
- The service worker caches only public build files and the shell; § 2's never-cached list is a test, not a comment.
- The local store is plaintext in the browser profile. Anyone with the unlocked device and its browser can read it,
  as they could the signed-in app. Sign-out removes it (§ 3). Stated in the tenant's generated `ui/README.md`.
- What a sign-out could not remove stays readable in that way, but no page of the app opens it: the sign-out's mark
  (§ 3) stands against the identity record, and it holds no user id and no name, only a random id, which stays while the
  next person is signed in (call, 2026-12-25, kit 1.11.0).
- The identity record is not trusted by any server code.
- An outbox body is attacker-controlled input like any form: the API validates it (protovalidate) and authorizes it;
  the route adds no privilege.
- The idempotency table is per user: one user cannot read or collide with another's keys.

### 9. Public pages (rides in the same release; independent of `ui.offline`)

v1.4 already lets a tenant make pages reachable without a session: `ui.public_paths`. What it lacks is a safe way
for such a page to call the API. `api.forService` and `api.forRequest` send the internal token, whose principal
passes every `service` rule and any permission `roles.yaml` gives the internal service (`go/rpc/chain.go`,
`go/acl/store.go`): a page open to the internet would hold the UI server's full privilege.

`tenant-kit-server` gains `api.anonymous()`: the same typed clients with no `Authorization` header, so the API sees
an anonymous caller and only RPCs whose `access` is `public` answer. The `add-screen` skill says a public page uses
nothing else. No `tenantkit check` rule: a path-based lint would be evaded by one helper import and would read as a
guarantee it is not. The API cannot see the visitor's address on an anonymous call (it trusts `X-Client-Address`
only beside the internal token), so throttling such pages is the manifest's `rate_limits` at the edge, as for login.

### 10. Failure modes

| Failure | What happens |
|---|---|
| Network drops mid-batch | Entries stay `waiting`; the retry gets `duplicate` for any that were applied |
| API down, UI up | `retry`; backoff to 5 min; the sync status says "N waiting" |
| UI container restarts | The route is stateless; the worker serves the shell; drain resumes |
| Browser killed mid-`store.write` | IndexedDB rolls the transaction back: neither the row nor the entry exists |
| Two tabs | One drains; both show the same state |
| Session expired | `sign_in`; nothing lost; resumes for the same user |
| A different user signs in | The first user's entries stay in their database, unsent, until they return |
| Entry permanently refused | `refused`, visible in the sync sheet; later entries continue |
| Browser evicts storage | Waiting entries are lost. The store calls `navigator.storage.persist()` at first write and the sync sheet says when the browser declined; the tenant's README states the risk |
| New deploy while offline | The old shell keeps working; the upload route's contract is versioned by a `v` field and a mismatch answers 409 `reload_needed`, shown as "Update ready" |
| Clock far wrong on the device | § 5's retention caveat |

### 11. Tests

- `go/rpc`: first call, replay, reused key with another body, race, refused call not stored, missing `ReplayTx`,
  oversized response, header from a non-session principal; on both store drivers.
- `protoc-gen-tenantkit` goldens for the option and its refusals; `refsvc` gains one replay-marked method.
- `tenant-kit-ui/offline`: store and outbox against `fake-indexeddb`: atomic write, order, states, backoff, lock and
  lease election, `onApplied`, user partition, sign-out.
- `tenant-kit-server`: the upload route against the in-process API stub: every row of § 5's table, `wrong_user`,
  the same batch posted twice, 401 mid-batch; `api.anonymous()` reaches a `public` method and no other.
- Generated tenant, kit-owned and independent of the sample (a tenant deletes the sample; trackstand will):
  `e2e/offline.spec.ts`: load, go offline (Playwright), an offline route still renders; a non-offline route shows the
  kit page; the never-cached list; a waiting worker does not reload the page; the empty sync sheet; a batch naming
  a method that is not replay-marked is `not_replayable`. `nojs.spec.ts` gains the JavaScript notice.
- Generated tenant, tenant-owned and written once, only with the key: the sample's `CreateItem` is replay-marked and
  uses `rpc.ReplayTx` (a conditional in the tenant-owned sample templates, as for `HasSSO`); a server-rendered
  `(app)/items` list and an `(offline)/items/new` page; `e2e/offline-items.spec.ts`: create offline, see
  "1 waiting", go online, see the item on the list exactly once; session ended mid-drain; a refused entry and a
  stuck entry in the sync sheet. Kit CI runs it on every generated tenant with the key.
- Covering set: two new configurations (`api-ui-local-offline`, `api-ui-sso-postgres-offline`);
  `coverage_test.go` requires the key. The cross product is unchanged. `upgrade-from` must stay green.
- Reference tenant: baselines for the sync status states and the sync sheet (updated by hand, as its README says).
- Not automated, stated in the release notes: iOS web views, storage eviction, real flaky networks.

## Left to the builder

- How the shell is obtained and cached (SvelteKit's fallback render or a dedicated route), provided § 2's behaviour
  and its tests hold. The SvelteKit facts here were read from current documentation, not 3.3.1's: check the
  service-worker module names against the pinned version.
- The store's TypeScript API surface beyond the operations named in § 4.
- The exact batch JSON and its `v` field; file names inside the template set; copy, within the design system.
- Whether `SyncStatus` polls or subscribes inside one tab.

## Owner decisions this document needs

1. Principle 4's exception for `(offline)` screens (§ 7).
2. Sign-out with unsent changes: the two-choice prompt (§ 3), rather than refusing sign-out or discarding.
3. Retention of 90 days for idempotency keys, fixed, not configurable (§ 5).
4. Section 8.2's second table and its four sentences for `(offline)` screens (§ 7).

## Calls made in writing this (mine; say if any is wrong)

- The browser library is a subpath of `@hom3lab/tenant-kit-ui`, not a third npm package (§ 4).
- The key is for tenants generated with it; switching it on later is refused for now (Non-goals).
- A server error that repeats five times blocks the queue and asks the person, rather than being skipped or
  dropped (§ 4).
- `rpc.ReplayTx`'s callback returns the response (§ 5).
- Public pages get an anonymous API client instead of the UI server's internal one (§ 9).
- The offline key is covered by two covering-set configurations, not by the cross product (§ 11).
- `api.anonymous()` ships in this release and document although it does not depend on the key (§ 9).
- With the key the kit owns the service worker and gives the tenant a `worker.ts` slot (§ 2).
- A sign-out leaves a mark in `localStorage`, so that nobody stays signed in on a device whose IndexedDB refuses to
  delete the identity record; "Sign out and keep" sets it too (§ 3, owner, 2026-12-25).
