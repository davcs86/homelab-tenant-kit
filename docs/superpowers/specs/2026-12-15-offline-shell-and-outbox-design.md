# Offline shell and outbox for tenant UIs — design

Date: 2026-12-15. Status: awaiting approval.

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
- A tenant without the key is byte-for-byte what the kit generates today, apart from one kit migration.
- A tenant can declare pages reachable without a session (trackstand's shared-ride page needs one; § 9).

## Non-goals

- Reading server data offline that the device never held. The local store holds what the tenant puts in it.
- Conflict resolution between devices. The outbox replays commands; the API decides. A tenant whose data two devices
  edit at once designs its own RPCs for that.
- The Background Sync, Periodic Sync and Push APIs. Chrome-only, absent from iOS web views; draining happens while
  the app is open.
- Server-to-browser sync (pulling changes). A tenant reads through its ordinary pages or its own RPCs.
- Native wrappers, and any promise about iOS browsers other than "degrades to online-only without a service worker".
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
- `hooks.server.ts` is kit-owned and its `PUBLIC` set is fixed: no tenant page is reachable without a session.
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

Templates live in a new set `go/scaffold/templates/ui-offline/` (kit-owned and tenant-owned halves, as `ui-sso`).
Turning the key on in an existing tenant follows whatever `ui.user_screens` does today (edit the key, `tenantkit
upgrade`); `tenantkit check` fails until `platform-tenant.yml` holds the entry of § 6.

### 2. Shell: service worker and manifest

Kit-owned `ui/src/service-worker.ts`, built and registered by SvelteKit.

- **Precache** on install: the build's immutable files and `static/`, in a cache named by the build version. Old
  caches are deleted on activate.
- **Offline routes.** Pages under the route group `ui/src/routes/(offline)/` are client-rendered (the kit-owned group
  layout sets `ssr = false`) and take no data from the server: `tenantkit check` refuses a `+page.server.ts`,
  `+layout.server.ts` or `+server.ts` under the group. For a navigation to one of them the worker tries the network
  for 3 s, then answers with the cached shell; the client router renders the route from the URL.
- **Every other navigation** goes to the network only. When it fails, the worker answers with a kit page: "You are
  offline", listing the offline routes (the group's entries in the tenant's `nav.ts`).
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

Kit-owned `GET /offline/identity` (session required) returns `{userId, username, permissions}`. The shell calls it on
every online start and stores the answer in the kit's own IndexedDB database. Offline, the shell and the offline
routes read that record.

- No record and no network: the offline routes show "Sign in needs a connection".
- The record is a display aid and a partition key, never an authority: every upload is authorized by the API.
- Local data is partitioned by user: one database per `(app, userId)`. Another person signing in on the device opens
  their own database and cannot reach the first one's through the UI.
- **Sign-out** (online): the outbox is drained first. Empty: that user's database and identity record are deleted.
  Not empty (uploads refused or failing): the person chooses "Sign out and keep N changes on this device" or "Stay".
- **Session ended while offline or mid-drain** (the route answers 401): the outbox pauses in state `sign_in`, the
  sync status says so, and it resumes after a sign-in as the same `userId`. Entries of another user are never sent:
  each entry carries its `userId`, and the route refuses a batch whose entries do not match the session's user.

### 4. Local store and outbox (browser)

A new subpath export of the existing package, `@hom3lab/tenant-kit-ui/offline` (no new npm package, no change to the
release pipeline; my call). Browser-only; it imports nothing from `tenant-kit-server`.

- `openStore({collections, version, migrate})`: a thin typed layer over IndexedDB for the current user's database.
  The tenant declares its collections (key path, indexes) in tenant-owned `ui/src/lib/offline/collections.ts`.
- `store.write(fn)`: one IndexedDB transaction in which the tenant changes its collections **and** enqueues outbox
  entries. A local change and the command that carries it to the server commit together or not at all.
- An entry: `{id, userId, method, body, createdAt, state, attempts, refusal?}`. `id` is 128 random bits (the
  idempotency key). `method` is a fully qualified RPC name; `body` is the request as protobuf JSON, built from the
  generated schema so a field that does not exist fails at enqueue. An entry whose encoded size exceeds 48 KB is
  refused at enqueue (`too_large`): the tenant splits its data across entries.
- **Order.** Entries drain strictly in enqueue order, one batch in flight. A batch is up to 50 entries and 56 KB.
- **States.** `waiting` → `sent` (acknowledged; the entry is deleted) or `refused` (permanent; kept, shown to the
  person, skipped by the drain so it never blocks later entries). The outbox as a whole is `idle`, `draining`,
  `offline`, `backing_off` or `sign_in`.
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
`protoc-gen-tenantkit` adds the marked methods to `permissions.gen.go` (`ReplayMethods`) and writes
`ui/src/lib/gen/replay.gen.ts` (method name → descriptor) for the route.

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
| `unavailable`, `deadline_exceeded`, `aborted`, `resource_exhausted`, `internal`, `unknown`, timeout | `retry` (+ retry-after seconds when the refusal has them) | stop; later entries are `not_attempted` |
| anything else (`invalid_argument`, `not_found`, `permission_denied`, `failed_precondition`, `already_exists`, …) | `refused` + the refusal's name and field | next entry |

The route holds no state and may be retried whole.

**API.** A step in `go/rpc`'s chain, after authorization, for calls that carry `Idempotency-Key`:

- Honoured only when the method is in `ReplayMethods` and the principal is a user authenticated by a session beside
  the internal token. Any other call carrying the header is refused (`idempotency_key_not_supported`): a caller that
  believes it is protected and is not would be worse than a refusal. The key must be 22–64 characters of
  `[A-Za-z0-9_-]`.
- Kit table `idempotency_keys(user_id, key, method, request_hash, response, created_at)`, primary key
  `(user_id, key)`; kit migration `0006_idempotency_keys.sql` in both dialects, applied for every tenant.
- Key present, same method and `request_hash` (SHA-256 of the request's deterministic protobuf encoding): the stored
  response is returned and the handler does not run. The log line carries `replayed: true`.
- Key present, different method or hash: refused `idempotency_key_reused` (`failed_precondition`).
- Key absent: the handler runs. **The key row and the handler's writes commit in one transaction**: the handler does
  its writes through `rpc.ReplayTx(ctx, func(tx) error)`, which opens the transaction on the store's writer, runs the
  function, inserts the key row with the response the handler returns, and commits. Only a success is stored; a
  refused call leaves nothing, so its retry runs again and is refused again.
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
- New component `SyncStatus` (`@hom3lab/tenant-kit-ui`), in the shell header only when `ui.offline` is on: one word
  and a count, never colour alone (principle 2): "Synced", "N waiting", "Offline · N waiting", "Sign in to sync",
  "N not accepted".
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
- The identity record is not trusted by any server code.
- An outbox body is attacker-controlled input like any form: the API validates it (protovalidate) and authorizes it;
  the route adds no privilege.
- The idempotency table is per user: one user cannot read or collide with another's keys.

### 9. Public pages (rides in the same release; independent of `ui.offline`)

Pages under the route group `ui/src/routes/(public)/` are reachable without a session: the kit's `signedIn` handle
lets through any request whose route id is inside the group. Their server code calls the API with `api.forService`,
so only RPCs whose `access` is `public` answer. `originGuard` still applies. The group is always available (no key);
a tenant with no such directory is unchanged. `tenantkit check` refuses a page in the group that imports the session
user. Rate limits for such paths are the manifest's `rate_limits`, as for login.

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
- Generated tenant (`ui.offline` on): the sample `Item` gets one offline page and one replay-marked RPC. New
  `e2e/offline.spec.ts`: load, go offline (Playwright), reload an offline route, create, see "1 waiting", go online,
  see it on the server-rendered list exactly once; the same batch posted twice; session ended mid-drain; a refused
  entry in the sync sheet; a non-offline route offline shows the kit page; the never-cached list; a waiting worker
  does not reload the page. `nojs.spec.ts` gains the JavaScript notice.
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
