# Offline shell and outbox Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A tenant generated with `ui: {offline: true}` loads with no network, keeps data in the browser and uploads queued writes exactly once; a public page (`ui.public_paths`) can call the API anonymously.

**Baseline:** kit `main` at `0843a0b` (v1.4.1 released, v1.4.2 in progress). Rebase onto the current `main` before starting and re-check every "Modify" path: the files below were read at that commit.

**Architecture:** Replay-marked RPCs commit their writes and an idempotency row in one transaction (`rpc.ReplayTx`). A kit-owned upload route on the UI server replays outbox entries to the API with the session's authority. A browser library under `@hom3lab/tenant-kit-ui/offline` holds the local store and the outbox; a kit-owned service worker serves a client-rendered shell for the `(offline)` route group.

**Tech Stack:** Go (connect-go, protogen), SQLite and PostgreSQL, SvelteKit 3.3.1 / Svelte 5 (adapter-node), IndexedDB, Vitest browser mode, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-15-offline-shell-and-outbox-design.md` (read it first; "§ n" below points there).

## Global Constraints

- The UI server stays the only caller of the API for a browser: no CORS, no browser-held credential.
- A tenant without `ui.offline` behaves as today; `scripts/upgrade-from-test.sh` stays green.
- `ui.offline` needs the `ui` part and is set at `tenantkit new` only; `check` and `upgrade` refuse it when the tenant-owned offline files are absent.
- Numbers, verbatim from the spec: entry ≤ 48 KB encoded; batch ≤ 50 entries and ≤ 56 KB; backoff 2 s doubling to 5 min with jitter; lease 30 s; `stuck` after 5 consecutive `server_error`; navigation timeout 3 s; route refuses `createdAt` older than 89 days; key rows kept 90 days; key `^[A-Za-z0-9_-]{22,64}$`; stored response ≤ 64 KiB; manifest `body_limit` ≥ 64KB.
- Fixed copy (§ 7): "Saved on this phone. It will be sent when you're back online." / "This couldn't be saved to your account: <refusal>. It's kept here until you discard it." / "Something went wrong on our side and this hasn't been sent. Try again, or discard it." / "This screen needs JavaScript" / "You are offline" / "Sign in needs a connection". Sync status words: "Synced", "N waiting", "Offline · N waiting", "Sign in to sync", "N not accepted".
- The service worker never calls `skipWaiting` on its own and never reloads a client; it caches only build files and the shell.
- Kit-owned files keep the `tenantkit: generated, do not edit` header; templates use `[[ ]]` delimiters; a new tenant-owned file is written once and gets a `tenantFilesSince` entry at the release's version (`go/scaffold/repo.go`).
- Every kit-owned file whose render changes for a configuration without the key gets an entry, with its reason and test, in `testdata/v1.3.5/changes.yaml` (and the older versions' files where the regeneration test asks): the test fails otherwise.
- Transaction helpers follow the kit's convention, `XxxTx(ctx, tx *sql.Tx, …)`.
- The SvelteKit facts in the spec came from current documentation, not 3.3.1's: check `$app/service-worker`, `$app/manifest` and `$app/env` against the pinned version before Task 8 and use the names it has.
- One deviation from the spec's wording, decided here: the replay mark is a field, `rpc.MethodAccess.Replay`, in the existing generated `Methods` table, not a second table; the option is therefore `rpc.WithReplay(db)`. Task 1 updates the spec's two sentences.

## Review Focus

- The device's storage refuses a write (quota, private mode): `store.write` rejects with `storage_unavailable`, neither the row nor the entry exists, and the caller can tell the person (Task 5).
- Another person signs in in a second tab while the first tab drains: the route answers 409 `wrong_user`, the drainer stops in `sign_in` and sends nothing more (Tasks 4 and 6).
- `/offline/identity` fails with anything but 401 (API down, 503): the cached identity and the local data stay; only a 401 moves the outbox to `sign_in` (Task 6).
- A malformed upload (not JSON, 51 entries, unknown `v`, a body that does not parse as the method's request): 400, 400, 409 `reload_needed`, and `refused: malformed` for that entry; never a 500 (Task 4).
- A handler does work outside `rpc.ReplayTx` and is replayed: the outside work runs again. The rule "no side effect outside the callback" is stated in the `add-offline-screen` skill and checked for the sample by a test that calls it twice and counts rows (Tasks 2 and 9).

---

### Task 1: The `replay` method option and its generated mark

**Files:**
- Modify: `proto/tenantkit/auth/v1/options.proto`, `go/scaffold/templates/base/kit/proto/tenantkit/auth/v1/options.proto.tmpl`
- Modify: `go/rpc/access.go`, `go/cmd/protoc-gen-tenantkit/access.go`, `go/cmd/protoc-gen-tenantkit/main.go`
- Test: `go/cmd/protoc-gen-tenantkit/plugin_test.go`
- Modify: `go/internal/refsvc/proto/ref/v1/*.proto` (mark `UpdateReport`), regenerate `go/gen`, `go/internal/refsvc/gen`, `ui/packages/tenant-kit-server/src/gen`
- Modify: `docs/superpowers/specs/2026-12-15-offline-shell-and-outbox-design.md` (§ 5: `ReplayMethods` → `MethodAccess.Replay`, `rpc.WithReplay(db)`)

**Interfaces — Produces:**
- Proto: `message Replay {}` and `extend google.protobuf.MethodOptions { Replay replay = 50003; }`.
- Go: `rpc.MethodAccess.Replay bool`, set in the generated `Methods` literal.
- TS: `permissions.gen.ts` additionally exports `export const replayProcedures: readonly string[]` (Connect procedures, `/pkg.v1.Service/Method`, sorted).

- [ ] **Step 1: Failing tests** in `plugin_test.go`: `TestReplayRecorded` (a unary method with `permission` access and the option → generated Go contains `Replay: true` for it and `false`-omitted for its neighbour; TS contains its procedure in `replayProcedures`); `TestReplayRefusedOnStreaming`; `TestReplayRefusedOnPublicAndService` (each fails generation with a message naming the method and "replay").
- [ ] **Step 2:** `go -C go test ./cmd/protoc-gen-tenantkit/ -run Replay` → FAIL.
- [ ] **Step 3:** Add the option to both proto files; read it in `methodAccess`; refuse as tested; write the field in `accessLiteral` and the array in `writeTS`.
- [ ] **Step 4:** Regenerate (`buf generate` as CI's "Generated code is fresh" step does) and mark `ref.v1` `UpdateReport`. Run the package tests and `TestConnectOutputUnchanged` → PASS.
- [ ] **Step 5:** Commit `feat(proto): the replay method option`.

### Task 2: Idempotent replay in the API (`rpc.ReplayTx`)

**Files:**
- Create: `go/migrate/kit/sqlite/0007_idempotency_keys.sql`, `go/migrate/kit/postgres/0007_idempotency_keys.sql` (0006 is `session_metadata`)
- Create: `go/rpc/replay.go`, `go/rpc/replay_test.go`
- Modify: `go/rpc/chain.go` (option, header step, log field), `go/internal/refsvc/server.go` (`UpdateReport` uses `ReplayTx`)
- Modify: `go/migrate/kit/equivalence_test.go` if it lists migrations
- Modify: `go/scaffold/templates/api/kit/api/cmd/__name__-api/main.go.tmpl` (`rpc.WithReplay(db)` on the API chain only, never the MCP chain)

**Interfaces:**
- Consumes: `rpc.MethodAccess.Replay` (Task 1); `store.DB.Writer()`, `store.IsUniqueViolation`; `principal.Principal{Kind, UserID, Session}`; `rpc.Refuse`.
- Produces:
  - Table `idempotency_keys(user_id TEXT, key TEXT, method TEXT, request_hash BLOB, response BLOB, created_at INTEGER, PRIMARY KEY (user_id, key))` with an index on `created_at`.
  - `func WithReplay(db *store.DB) Option`
  - `func ReplayTx[T proto.Message](ctx context.Context, fn func(tx *sql.Tx) (T, error)) (T, error)`
  - Header `Idempotency-Key`; refusal names `idempotency_key_not_supported` (`invalid_argument`), `idempotency_key_reused` (`failed_precondition`); log attribute `replayed` (bool).

How it works (the interceptor cannot build a typed Connect response, so the handler always runs and `ReplayTx` decides):
- After `admit`, a call with the header is refused `idempotency_key_not_supported` unless the method has `Replay`, the principal is a `User` with `Session`, and the key matches the pattern. The chain then puts a replay state in the context: db, user id, key, procedure, SHA-256 of the request's deterministic encoding, and a `used` flag. With `WithReplay` set, a call without the header gets a state with an empty key.
- `ReplayTx` begins a transaction on the writer. Empty key: run `fn`, commit, return. With a key: select the row; same method and hash → roll back, unmarshal `response` into a new `T`, mark `used` and `replayed`, return it without running `fn`; different method or hash → `idempotency_key_reused`; absent → run `fn`, marshal the result (over 64 KiB → roll back, `internal`, one ERROR line naming the method), delete rows with `created_at` older than 90 days, insert the row, commit. A unique violation on insert → roll back, `aborted`. `fn`'s error rolls back and is returned as is.
- No state in the context (no `WithReplay`) → `ReplayTx` returns an `internal` error naming the missing option.
- After `next` returns success for a keyed call whose `used` flag is unset → the chain answers `internal` and logs ERROR `replay-marked handler did not use rpc.ReplayTx` with the procedure.

- [ ] **Step 1: Failing tests** in `replay_test.go`, each on both drivers through `storetest` and the `refsvc` server: `TestReplayFirstCallStoresAndReturns`; `TestReplaySameKeyReturnsFirstAnswerWithoutRunning` (a counter inside `fn` stays 1; log has `replayed=true`); `TestReplaySameKeyOtherBodyRefused`; `TestReplayKeyIsPerUser` (two users, one key, both run); `TestReplayRefusedCallStoresNothing` (handler error, then success with the same key runs); `TestReplayRace` (two goroutines, one key: one result each of success and success-or-`aborted`, counter 1 after the `aborted` one retries); `TestReplayHandlerWithoutReplayTxIsInternal`; `TestReplayOversizedResponseIsInternalAndRolledBack`; `TestReplayHeaderRefused` (table: unmarked method, access-token principal, service principal, key of 21 characters, key with `+`); `TestReplayNoHeaderIsPlainTransaction`; `TestReplayPrunesRowsOlderThan90Days` (clock injected as the session manager does).
- [ ] **Step 2:** `go -C go test ./rpc/ -run Replay` → FAIL (undefined).
- [ ] **Step 3:** Write the two migrations (identical columns; `BYTEA` for the blobs on PostgreSQL) and `replay.go`; wire the chain; convert `refsvc`'s `UpdateReport`.
- [ ] **Step 4:** `go -C go test -race ./rpc/ ./migrate/... ./internal/...` → PASS, with `TENANTKIT_TEST_POSTGRES` set as the README describes.
- [ ] **Step 5:** Add `rpc.WithReplay(db)` to `main.go.tmpl`; `go -C go test ./scaffold/ -run 'TestScaffold|TestRegeneration'` → PASS.
- [ ] **Step 6:** Commit `feat(rpc): idempotent replay through ReplayTx`.

### Task 3: The anonymous client

**Files:**
- Modify: `ui/packages/tenant-kit-server/src/client.ts`, `src/index.ts`, `README.md`; Test: `tests/client.test.ts`, `tests/stub-api.ts`

**Interfaces — Produces:**
- `ApiClient.anonymous(): Pick<Clients, 'service'>`: clients that send no `Authorization`, no `x-session-token` and no `x-client-address`.
- Nothing for session expiry: `WhoAmIResponse.expires_at` and `sliding` exist since v1.4; Task 4 reads them.

- [ ] **Step 1: Failing tests:** `anonymous() sends no credential headers` (the stub records headers; none of the three present) and `anonymous() reaches a public method and is refused by a service method` (stub: `GetStatus` public → ok; a `service` method → `unauthenticated`).
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement; add the README row.
- [ ] **Step 4:** `pnpm -C ui --filter @hom3lab/tenant-kit-server test` → PASS.
- [ ] **Step 5:** Commit `feat(server): api.anonymous()`.

### Task 4: The identity and upload routes (`tenant-kit-server`)

**Files:**
- Create: `ui/packages/tenant-kit-server/src/offline.ts`; Test: `tests/offline.test.ts`
- Modify: `src/index.ts`, `README.md`, `tests/stub-api.ts` (a replay-marked method that records its `Idempotency-Key` and can be scripted to fail)

**Interfaces:**
- Consumes: `ApiClient.forRequest`, `refusalOf`, `event.locals.user`; `replayProcedures` (Task 1).
- Produces:
  - `offlineRoutes(options: { api: ApiClient; services: GenService[]; replay: readonly string[] }): { identity: RequestHandler; outbox: RequestHandler }`
  - `identity` (GET): 401 without a session; else `{ userId, username, permissions, sessionExpiresAt, sliding }` (`sessionExpiresAt` an ISO string or null, both from `WhoAmI`).
  - `outbox` (POST) request: `{ v: 1, entries: OutboxUpload[] }`, `OutboxUpload = { id: string; userId: string; method: string; body: JsonValue; createdAt: string }`.
  - Response 200: `{ results: EntryResult[] }` aligned with `entries`, `EntryResult = { id: string; result: 'applied' | 'duplicate' | 'refused' | 'retry' | 'server_error' | 'not_attempted'; response?: JsonValue; refusal?: { name: string; field?: string }; retryAfterSeconds?: number }`.
  - Batch-level answers: 400 (not JSON, no `entries`, more than 50); 401 `{ results }` with the results so far when the API says `unauthenticated` (and without a session at all); 409 `{ error: 'wrong_user' }`; 409 `{ error: 'reload_needed' }` for any `v` but 1.
  - `applied` vs `duplicate`: the API's response header `x-replayed: true` (set by the chain on a replay hit; add it in `go/rpc/chain.go` with a test in `replay_test.go`).

- [ ] **Step 1: Failing tests** in `offline.test.ts` against the stub API: one test per row of § 5's table (success → `applied` with the response JSON; replay → `duplicate`; `unauthenticated` → 401 with earlier results; each of `unavailable`, `deadline_exceeded`, `aborted`, `resource_exhausted` and a timeout → `retry`, later entries `not_attempted`, `retryAfterSeconds` from a refusal's `RetryInfo`; each of `internal`, `unknown`, `data_loss`, `unimplemented` → `server_error`, later `not_attempted`; `invalid_argument`, `not_found`, `permission_denied`, `failed_precondition`, `already_exists` → `refused` with the refusal's name and field, next entry still called). Plus: `wrong_user` calls nothing; a method outside `replay` → `refused: not_replayable`; `createdAt` 90 days old → `refused: expired`, 88 days → called; `createdAt` in the future → called; a body that does not parse as the request → `refused: malformed`; the four malformed-upload cases of Review Focus; the same batch posted twice → second is all `duplicate`; the `Idempotency-Key` sent equals the entry's `id`; `identity` 401 and 200.
- [ ] **Step 2:** `pnpm -C ui --filter @hom3lab/tenant-kit-server test offline` → FAIL.
- [ ] **Step 3:** Implement. Resolve a procedure to `service.method` by `/${service.typeName}/${method.name}`; parse the body with the method's input schema (`fromJson`, unknown fields refused); call through `api.forRequest(event).service(desc)` with the header.
- [ ] **Step 4:** Suite → PASS; `pnpm -C ui check && pnpm -C ui lint`.
- [ ] **Step 5:** Commit `feat(server): offline identity and outbox routes`.

### Task 5: Local store and outbox entries (`@hom3lab/tenant-kit-ui/offline`)

**Files:**
- Create: `ui/packages/tenant-kit-ui/src/lib/offline/{index,store,entries,identity}.ts`
- Modify: `ui/packages/tenant-kit-ui/package.json` (export `./offline`), `tests/package.node.test.ts`
- Test: `tests/offline-store.browser.test.ts`

**Interfaces — Produces:**
```ts
type Collections = Record<string, { keyPath: string | string[]; indexes?: Record<string, string | string[]> }>;
type EntryState = 'waiting' | 'refused' | 'stuck';
type Entry = { id: string; userId: string; method: string; body: JsonValue; createdAt: string;
  state: EntryState; attempts: number; serverErrors: number; refusal?: { name: string; field?: string }; group?: string };
type Identity = { userId: string; username: string; permissions: string[]; sessionExpiresAt: string | null; sliding: boolean; fetchedAt: string };

openStore(opts: { app: string; userId: string; version: number; collections: Collections;
  migrate?: (db: IDBDatabase, from: number) => void }): Promise<Store>;
interface Store {
  write<T>(fn: (tx: WriteTx) => T | Promise<T>): Promise<T>;        // one IndexedDB transaction
  read<T>(collection: string, key: IDBValidKey): Promise<T | undefined>;
  list<T>(collection: string, opts?: { index?: string; range?: IDBKeyRange; limit?: number }): Promise<T[]>;
  entries(filter?: { group?: string; states?: EntryState[] }): Promise<Entry[]>;
  discard(filter: { group?: string; ids?: string[]; states?: EntryState[] }): Promise<number>;
  destroy(): Promise<void>;                                          // deletes this user's database
}
interface WriteTx {
  put(collection: string, value: unknown): void;
  delete(collection: string, key: IDBValidKey): void;
  enqueue<Req>(method: { procedure: string; input: GenMessage<Req> }, message: Req, opts?: { group?: string }): string; // returns the entry id
}
readIdentity(app: string): Promise<Identity | undefined>;
writeIdentity(app: string, identity: Identity | null): Promise<void>;
class OfflineError extends Error { code: 'storage_unavailable' | 'too_large' | 'schema' }
```
Database names: `tk:<app>:u:<userId>` (the tenant's collections plus the reserved store `__outbox`, keyed by an auto-increment sequence with a unique index on `id`), and `tk:<app>:kit` (the identity record and the drain lease). `enqueue` encodes with `toJson`, generates `id` as 16 random bytes base64url (22 characters), and throws `too_large` over 48 KB of UTF-8 JSON. The first `write` calls `navigator.storage.persist()` once and records the answer in the kit database.

- [ ] **Step 1: Failing tests** (Vitest browser mode, real IndexedDB, a fresh `app` name per test): a `write` that puts a row and enqueues commits both; a `write` whose callback throws leaves neither; entries come back in enqueue order; `too_large` at 48 KB + 1 and nothing stored; two `userId`s do not see each other's rows or entries; `entries({group})` and `discard({group, states})` (returns the count, one transaction); `destroy` removes the database; identity round-trip and `null` clears it; with `indexedDB.open` stubbed to fail, `openStore` rejects `storage_unavailable`; with a transaction aborted by `QuotaExceededError`, `write` rejects `storage_unavailable` and nothing is stored; a `message` that does not match the schema throws `schema`; the generated `id` matches `^[A-Za-z0-9_-]{22}$`.
- [ ] **Step 2:** `pnpm -C ui --filter @hom3lab/tenant-kit-ui test offline-store` → FAIL.
- [ ] **Step 3:** Implement the four files; add the export (`types` and `default` conditions; no `svelte` condition, the library has no components).
- [ ] **Step 4:** Tests, `pnpm -C ui check`, `pnpm -C ui --filter @hom3lab/tenant-kit-ui build` (publint strict) → PASS.
- [ ] **Step 5:** Commit `feat(ui): the offline local store and outbox entries`.

### Task 6: The drainer

**Files:**
- Create: `ui/packages/tenant-kit-ui/src/lib/offline/{outbox,lock}.ts`; export from `offline/index.ts`
- Test: `tests/offline-outbox.browser.test.ts`

**Interfaces:**
- Consumes: `Store`, `Entry`, identity functions (Task 5); the route's JSON contract (Task 4).
- Produces:
```ts
type OutboxState = 'idle' | 'draining' | 'offline' | 'backing_off' | 'sign_in' | 'blocked';
type OutboxStatus = { state: OutboxState; waiting: number; refused: number; stuck: number; persisted: boolean | null; reloadNeeded: boolean };
createOutbox(opts: { app: string; store: Store; endpoint?: string /* '/offline/outbox' */; identityEndpoint?: string /* '/offline/identity' */;
  fetch?: typeof fetch; now?: () => number; random?: () => number }): Outbox;
interface Outbox {
  status: { subscribe(run: (s: OutboxStatus) => void): () => void };   // a Svelte-compatible readable
  start(): void; stop(): void;      // listens to online, visibilitychange, enqueue notifications, the timer
  kick(): Promise<void>;            // one drain attempt now
  retryStuck(id: string): Promise<void>;
  refreshIdentity(): Promise<Identity | undefined>;
  onApplied<Res>(procedure: string, handler: (tx: WriteTx, entry: Entry, response: JsonValue) => void): void;
}
```
Rules: one batch in flight, built from the head of the queue up to 50 entries and 56 KB, skipping `refused`; a `stuck` head sends nothing (`blocked`). Per result: `applied`/`duplicate` → run the `onApplied` handler and delete the entry in one transaction; `refused` → state `refused` with the refusal; `retry` → `attempts+1`, `backing_off` (the larger of the backoff and `retryAfterSeconds`); `server_error` → `serverErrors+1`, at 5 state `stuck`; any other result resets `serverErrors` to 0. A network failure → `offline` when `navigator.onLine` is false, else `backing_off`; it never touches `serverErrors`. 401 or 409 `wrong_user` → `sign_in`, no retry until `refreshIdentity()` returns the entries' `userId`. 409 `reload_needed` → `reloadNeeded: true`, `backing_off`. `refreshIdentity`: 200 writes the identity; 401 moves to `sign_in` and keeps the cached identity and all data; any other failure changes nothing. Election: `navigator.locks.request('tk:<app>:drain', { ifAvailable: true })`; without the API, a lease row in the kit database renewed every 10 s, taken over after 30 s. Other tabs learn of changes over `BroadcastChannel('tk:<app>')`, else poll the store every 2 s.

- [ ] **Step 1: Failing tests** with a scripted `fetch`, injected `now` and `random`: results are applied in order and `onApplied` sees the response in the deleting transaction; a `retry` stops the batch and the next attempt resends from that entry; backoff sequence 2, 4, 8 … capped at 300 s, reset by a success; `retryAfterSeconds: 30` beats a 2 s backoff; five `server_error` in a row → `stuck`, state `blocked`, nothing sent until `retryStuck`; four `server_error` then a `retry` → counter 0; a `refused` entry does not block the next; a batch never exceeds 50 entries or 56 KB; a thrown `fetch` with `onLine` false → `offline` and `serverErrors` untouched; 401 → `sign_in`, then `refreshIdentity` with the same user resumes and with another user does not; 409 `wrong_user` → `sign_in` and no further request; identity endpoint 503 leaves the cached identity; `reload_needed` sets the flag; two outboxes on one store (two "tabs"): only one sends, and after it stops the other takes over within 30 s on the lease path (run once with `navigator.locks` deleted); an enqueue triggers a drain without `kick`.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Implement `outbox.ts` and `lock.ts`.
- [ ] **Step 4:** Tests and `pnpm -C ui check` → PASS.
- [ ] **Step 5:** Commit `feat(ui): the outbox drainer`.

### Task 7: `SyncStatus`, the sync sheet, and the design system

**Files:**
- Create: `ui/packages/tenant-kit-ui/src/lib/components/sync-status/{SyncStatus.svelte,index.ts}`, `src/lib/patterns/SyncSheet.svelte`
- Modify: `src/lib/index.ts`; `ui/design-system/{DESIGN,COMPONENTS,PATTERNS,VERIFICATION,SECTIONS}.md` and their vendored copies under `go/scaffold/templates/base/kit/.agents/design-system/`
- Test: `tests/sync.browser.test.ts`; `tests/design-docs.node.test.ts` must pass unchanged in logic

**Interfaces:**
- Consumes: `OutboxStatus`, `Outbox`, `Store.entries`, `Store.discard` (Tasks 5–6).
- Produces: `<SyncStatus status={OutboxStatus} href="/offline/sync" deferSignIn={string | undefined} />`; `<SyncSheet {outbox} {store} names={Record<string, string>} updateReady={boolean} onUpdate={() => void} />`.

- [ ] **Step 1: Failing tests:** each status renders its exact word from Global Constraints, with a count and an icon, and passes axe; `deferSignIn` replaces the sign-in link with that sentence; the sheet lists waiting entries by display name and age, groups entries sharing a `group` into one row with a count, shows a refused entry's sentence with "Discard" and "Copy details", a stuck entry's sentence with "Try again", "Discard" and "Copy details", "Update ready" only when `updateReady`, and "The browser may remove unsent changes" when `persisted` is false; "Discard" removes the entry after the design system's confirmation.
- [ ] **Step 2:** Run → FAIL.
- [ ] **Step 3:** Build both from existing components (`badge`, `sheet`, `alert-dialog`, `button`); tokens only.
- [ ] **Step 4:** Docs: principle 4's exception and § 8.2's second table (the four sentences) in `DESIGN.md`; the component and the pattern in `COMPONENTS.md` and `PATTERNS.md`; the offline checks in `VERIFICATION.md`; copy to the vendored set. `pnpm -C ui test` and `go -C go test ./scaffold/ -run 'Skills|Design'` → PASS.
- [ ] **Step 5:** Commit `feat(ui): sync status and sheet; design system offline rules`.

### Task 8: Scaffold — the key, the hooks, the worker and the kit's routes

**Files:**
- Modify: `go/scaffold/config.go` (`UI.Offline *bool`, `Config.Offline()`, refused without `ui`), `go/scaffold/render.go` (`Offline bool` in the template data; `uiFiles` adds set `ui-offline` when on), `go/scaffold/repo.go` (`Check`/`Upgrade` rules), `go/scaffold/manifest.go` (`body_limit` requirement)
- Modify: `go/scaffold/templates/ui/kit/ui/src/hooks.server.ts.tmpl`
- Modify: `go/scaffold/templates/ui/kit/ui/src/routes/(app)/+layout.svelte.tmpl` and `go/scaffold/templates/ui/tenant/ui/src/lib/slots/Layout.svelte.tmpl` (with the key, the layout hands the `Layout` slot a `sync` prop and the default slot places `SyncStatus` in the header); `testdata/v1.3.5/changes.yaml`
- Create (kit-owned, `go/scaffold/templates/ui-offline/kit/ui/`): `src/service-worker/index.ts.tmpl`, `src/service-worker/tsconfig.json.tmpl`, `src/lib/offline/routes.ts.tmpl`, `src/lib/offline/client.ts.tmpl`, `src/lib/server/offline.ts.tmpl`, `src/routes/(offline)/+layout.ts.tmpl`, `src/routes/(offline)/+layout.svelte.tmpl`, `src/routes/(offline)/offline/sync/+page.svelte.tmpl`, `src/routes/(offline)/offline/shell/+page.svelte.tmpl`, `src/routes/offline/identity/+server.ts.tmpl`, `src/routes/offline/outbox/+server.ts.tmpl`, `src/routes/offline/page/+page.svelte.tmpl` (the "You are offline" page, precached), `src/routes/manifest.webmanifest/+server.ts.tmpl`, `e2e/offline.spec.ts.tmpl`
- Create (tenant-owned, `go/scaffold/templates/ui-offline/tenant/ui/`): `src/lib/slots/worker.ts.tmpl` (default: no listener), `src/lib/offline/collections.ts.tmpl`, `src/lib/offline/app.ts.tmpl`, `static/icons/{icon-192,icon-512,maskable-512}.png`
- Test: `go/scaffold/offline_test.go`; `go/scaffold/templates/ui/kit/ui/e2e/nojs.spec.ts.tmpl`

**Interfaces:**
- Consumes: `offlineRoutes` (Task 4), `openStore`, `createOutbox` (Tasks 5–6), `SyncStatus`, `SyncSheet` (Task 7), `replayProcedures` (Task 1).
- Produces for tenants: `$lib/offline/client` exports `offline(): Promise<{ store: Store; outbox: Outbox; identity: Identity } | { reason: 'no_identity' }>` (opens the current user's store with the tenant's `collections.ts`, starts the outbox once per page); `collections.ts` exports `collections`, `version`, `migrate`, `names`; `app.ts` exports `displayName`, `shortName`.

Decisions:
- Hooks, for every tenant: a request without a session whose path starts with `/api/` or `/offline/` gets 401 (empty body), not the redirect to `/login?next=…`, unless `ui.public_paths` admits it. Nothing else in the hooks changes; public pages stay `ui.public_paths`.
- The worker imports `$lib/slots/worker` after adding its own listeners. `Check` refuses a tenant file `ui/src/service-worker.*` when the key is on.
- `routes.ts`: `offlineRoutes: RegExp[]` built from `import.meta.glob('/src/routes/(offline)/**/+page.svelte')` keys (group names dropped, `[param]` → `[^/]+`).
- The worker: precache build files, `static/`, `/offline/shell` and `/offline/page` at install; for a navigation matching `offlineRoutes`, race the network against 3 s, then answer with the cached shell; for any other navigation, network only, and on failure the cached `/offline/page`; never cache anything else; on `message` `{ type: 'activate' }` call `skipWaiting`, and nowhere else.
- First prove the shell: Step 3 below. If a shell fetched from `/offline/shell` does not render another offline route, fall back to fetching each parameter-free `offlineRoutes` URL at install and caching each under its own URL; say which was used in the commit message.
- `Check` refuses: `+page.server.ts`, `+layout.server.ts` or `+server.ts` under `ui/src/routes/(offline)/`; `ui.offline: true` when `ui/src/lib/offline/collections.ts` is absent ("ui.offline is set when a tenant is generated; this tenant was generated without it"); with the key, a UI route in `platform-tenant.yml` without `body_limit` of at least 64KB. `Upgrade` refuses the same absent-file case before writing anything.
- Sign-out with the key on (§ 3): the shell's sign-out control runs client code first. It calls `outbox.kick()`; with no entries left it calls `store.destroy()` and `writeIdentity(app, null)`, then posts to `/logout`; with entries left it opens a dialog with two actions, "Sign out and keep N changes on this device" (posts to `/logout`, deletes nothing) and "Stay". Without JavaScript the existing form posts as today.
- The offline layout renders the shell from the cached identity, registers nothing itself (SvelteKit registers the worker), shows "Sign in needs a connection" for `no_identity`, and carries `<noscript>` with "This screen needs JavaScript" (through `transformPageChunk` in the hooks when the route is in the group).

- [ ] **Step 1: Failing Go tests** in `offline_test.go`: `TestOfflineNeedsUI`; `TestOfflineOffRendersNoOfflineFiles` (no path contains `offline` or `service-worker`); `TestOfflineOnRendersTheSet`; `TestCheckRefusesServerFilesUnderOfflineGroup`; `TestCheckRefusesATenantWorkerWithOffline`; `TestHooksAnswer401UnderApiAndOffline` (and not for a `ui.public_paths` entry under `/api/`); `TestCheckRefusesOfflineWithoutTenantFiles`; `TestUpgradeRefusesOfflineWithoutTenantFiles` (the tree is unchanged afterwards); `TestCheckNeedsBodyLimitWithOffline`.
- [ ] **Step 2:** `go -C go test ./scaffold/ -run 'Offline|Check|Upgrade'` → FAIL; implement the Go side → PASS.
- [ ] **Step 3: The kit-owned e2e** `offline.spec.ts.tmpl` (Chromium, `context.setOffline`): after one online visit, offline, `/offline/sync` renders its heading; a non-offline route shows "You are offline" with links to the offline routes in `nav.ts`; the Cache Storage holds no entry whose URL is `__data.json`, starts with `/offline/identity` or `/offline/outbox`, or is an `(app)` page; a second worker version waits and the page does not reload until the sheet's "Update ready" is used; the sync sheet's empty state; a signed-in `POST /offline/outbox` naming an unmarked method answers `not_replayable`; signed out, `/offline/outbox` and `/api/x` answer 401 and `/account` redirects; `/manifest.webmanifest` is JSON with `display: "standalone"` and the three icons; signing out with an empty outbox removes the user's IndexedDB database (`indexedDB.databases()` no longer lists it). In `nojs.spec.ts.tmpl`, with the key: an offline route shows "This screen needs JavaScript".
- [ ] **Step 4:** Write the templates. Generate `testdata/configs/api-ui-local-offline.yaml` (create it: `api-ui-local.yaml` plus `ui: {offline: true}`) with `tenantkit new --kit-path`, then in it `pnpm install && pnpm check && scripts/ui-e2e.sh` → PASS.
- [ ] **Step 5:** `scripts/generated-ui-smoke.sh` on a configuration without the key → PASS (the hooks change is the only difference).
- [ ] **Step 6:** `go -C go test ./scaffold/ -run 'Regeneration|TenantFilesSince'` → PASS, with the `changes.yaml` entries for the hooks, the `(app)` layout and `tenantkit.sum`.
- [ ] **Step 7:** Commit `feat(scaffold): ui.offline: worker, routes and checks`.

### Task 9: The sample, the covering set and upgrade safety

**Files:**
- Modify (tenant-owned, conditional on `.Offline`): `go/scaffold/templates/api/tenant/proto/__pkg__/v1/__pkg__.proto.tmpl` (`CreateItem` gains the `replay` option and a client-supplied `id`), `api/internal/service/service.go.tmpl`, `api/internal/service/service_test.go.tmpl`, `api/internal/store/items.go.tmpl` (`CreateItemTx(ctx, tx *sql.Tx, id, title string)`)
- Create (tenant-owned, `ui-offline/tenant/ui/`): `src/routes/(app)/items/+page.server.ts.tmpl`, `+page.svelte.tmpl`, `src/routes/(offline)/items/new/+page.svelte.tmpl`, `e2e/offline-items.spec.ts.tmpl`; add both pages to the sample `nav.ts`
- Create: `testdata/configs/api-ui-local-offline.yaml` (Task 8), `testdata/configs/api-ui-sso-postgres-offline.yaml`
- Modify: `go/scaffold/coverage_test.go`, `go/scaffold/repo.go` (`tenantFilesSince` entries at the release's version for every new tenant-owned path), `.github/workflows/ci.yml` if it lists the covering set by name, `scripts/upgrade-from-test.sh` only if it needs the new files named

**Interfaces — Consumes:** `rpc.ReplayTx` (Task 2), `offline()` (Task 8), `WriteTx.enqueue` (Task 5).

- [ ] **Step 1: Failing tests.** Generated Go test (`service_test.go.tmpl`, with the key): `TestCreateItemTwiceWithOneKeyMakesOneRow` (two calls, one `Idempotency-Key`, one row, same response). Tenant-owned e2e `offline-items.spec.ts`: offline, add an item on `/items/new`, see "Saved on this phone. It will be sent when you're back online." and "1 waiting"; online, the status reaches "Synced" and `/items` lists the title exactly once; with the session cookie cleared mid-drain the status is "Sign in to sync" and after signing in it reaches "Synced"; an item the API refuses (a title over the proto's limit, enqueued through a test hook) shows under "not accepted" with "Discard"; with the API stopped by the test's server control, five attempts make the entry stuck, with "Try again"; signing out with a refused entry left offers "Sign out and keep 1 changes on this device" and "Stay", and after the first the entry is still there on the next sign-in.
- [ ] **Step 2:** `go -C go test ./scaffold/ -run Coverage` → FAIL until the key is in a covering configuration; add both configurations.
- [ ] **Step 3:** Write the sample: the page does one `store.write` that puts the item in an `items` collection and enqueues `CreateItem` with the item's id as `group`.
- [ ] **Step 4:** `scripts/generated-tenants.sh testdata/configs/api-ui-local-offline.yaml testdata/configs/api-ui-sso-postgres-offline.yaml` → both PASS. `scripts/upgrade-from-test.sh v1.0.0 testdata/configs/api-ui-local.yaml` → PASS. `go -C go test -race ./...` → PASS.
- [ ] **Step 5:** Commit `feat(scaffold): the offline sample and its covering configurations`.

### Task 10: Skills, documents, reference baselines

**Files:**
- Create: `skills/add-offline-screen/SKILL.md` and its vendored copy `go/scaffold/templates/base/kit/.agents/skills/add-offline-screen/SKILL.md.tmpl`
- Modify: `skills/{add-screen,add-rpc,setup-tenant,platform-manifest}/SKILL.md` and their vendored copies; `go/scaffold/templates/base/kit/.agents/tenantkit.md.tmpl`; `README.md`; `ui/packages/tenant-kit-ui/README.md`; the generated `ui/README.md` template (local data is plaintext in the browser profile; the browser may evict unsent changes)
- Modify: `testdata/reference/` (overlay states for each sync status and the sheet), baselines by `scripts/reference-tenant.sh --update`, by hand

- [ ] **Step 1:** Write `add-offline-screen`: when to use; a page under `(offline)`, a collection, a replay-marked RPC whose handler does all its work inside `rpc.ReplayTx` with no side effect outside it, `enqueue` in the same `store.write` as the local change, a `names` entry; a `/api/` endpoint for reads; the checks (`tenantkit check`, the handler's twice-with-one-key test, `scripts/ui-e2e.sh`). In `add-screen`: a page under `ui.public_paths` calls the API through `api.anonymous()` and nothing else.
- [ ] **Step 2:** `go -C go test ./scaffold/ -run Skills` → PASS (every command a skill cites resolves).
- [ ] **Step 3:** README rows for `go/rpc` (replay), `tenant-kit-server` (`offlineRoutes`, `anonymous`), `tenant-kit-ui` (`./offline`, `SyncStatus`), the new optional key in "Optional keys", the covering-set count (26 → 28).
- [ ] **Step 4:** Add the reference states and update the baselines; `scripts/reference-tenant.sh` → PASS at zero differing pixels.
- [ ] **Step 5:** Full gate, as `ci.yml` runs it: `gofmt -l .`, `go vet ./...`, `go test -race ./...` (with PostgreSQL), `pnpm -C ui check && pnpm -C ui lint && pnpm -C ui test && pnpm -C ui build`, `scripts/generated-tenants.sh` over `testdata/configs/*.yaml` → all PASS.
- [ ] **Step 6:** Commit `docs: offline skills, READMEs and reference baselines`.

## After the plan

Releasing is the kit's `release` workflow on `main` after a green `ci.yml` and a dispatched `cross-product.yml`; it is not part of this plan. Not automated, to state in the release notes: iOS web views (Bluefy has no service worker), storage eviction, real flaky networks.
