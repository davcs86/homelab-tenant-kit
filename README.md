# homelab-tenant-kit

The harness most of the homelab's apps are built with. It gives each app's repository the same guides for the AI agents that
work in it, the same checks on what they produce, and the shared code underneath: a Go module, two npm packages and a generator.
The apps are small Go services, with a SvelteKit UI where they need one.

The kit is the repeatable rules; [homelab-platform](https://github.com/davcs86/homelab-platform) is the standard environment
those rules assume. [How this is built](https://github.com/davcs86/homelab-platform/blob/main/docs/how-this-is-built.md) tells
why the two are divided this way, what that cost, and which apps run on it.

| | Guide, before the change | Check, after it |
|---|---|---|
| Permissions | [`add-rpc`](skills/add-rpc/SKILL.md) and [`add-role-or-permission`](skills/add-role-or-permission/SKILL.md) | A method without an `access` option fails code generation |
| Screens | [`add-screen`](skills/add-screen/SKILL.md) and the [design system](ui/design-system/README.md) | End-to-end tests check accessibility in light and dark, at 390, 980 and 1280 px |
| Kit-owned files | A header in each names the kit as its owner | `tenantkit check` fails the app's CI when one was edited, and `upgrade` refuses to run |
| Fit with the platform | [`platform-manifest`](skills/platform-manifest/SKILL.md) | The app's CI tests its manifest against the platform's schema |

Every guide is copied into the app at the kit's version (`.agents/`), so `tenantkit upgrade` moves the guides, the checks and
the code together. When a problem in one app has its cause here, it is fixed here:
[what moved into the kit](docs/ux-audit/PROMOTION.md) after the December audit is an example.

The rules for changing the kit itself are in [`AGENTS.md`](AGENTS.md).

## What is in this repository

| Path | What it is |
|---|---|
| `proto/tenantkit/auth/v1/options.proto` | Options every RPC carries: `access` (a permission, `public`, `service`, or `authenticated` for any signed-in user; `resource_type` marks a list method), `mcp_tool`, `replay` (an offline outbox may send the method again: it answers the first call's response), `own_idempotency_key` (v1.5.1: the method reads `Idempotency-Key` itself, so the chain passes it through and never replays it; not beside `replay`), and the `resource` field option |
| `go/` | The Go module `github.com/davcs86/homelab-tenant-kit/go` |
| `go/cmd/protoc-gen-tenantkit/` | Protobuf plugin that writes `permissions.gen.go` (which embeds the tool list as `MCPTools`), `permissions.gen.ts` and `mcp_tools.gen.json` per package; a tool's input schema states the protovalidate bounds, sizes, choices and oneof exclusivity it can; with `emit=ts`, only `permissions.gen.ts` |
| `go/rpc/` | The Connect interceptor chain: every call is authenticated, validated and authorized against the generated access table, and logged as one JSON line; `Refuse` is a refusal whose message is exactly a stable error name, with `WithField`, `WithRetryAfter` and `WithQuota` adding google.rpc `BadRequest`, `RetryInfo` and `QuotaFailure` details; a request that breaks a validation rule is refused so, as `invalid_argument` with the field's path, its `BadRequest` descriptions the validator's text; `TLSConfig` sets up mutual TLS 1.3 on a standard `http.Server` and `http.Client` (key pair re-read when a file's modification time or size changes, a pair outside its validity never replacing the last good one; CAFile is read once: rotating the CA needs a restart), and its `PeerAuthenticator` makes a peer whose one DNS SAN in `AllowedPeers` (lowercase DNS names, checked at start) matches a service principal of that name, never the internal one; `service_auth: mtls` is refused until the home-VM kind exists; `WithReplay(db)` has a replay-marked method honour an `Idempotency-Key` from a session user, and its handler's `ReplayTx(ctx, fn)` commits fn's writes and the key's row (the first answer, at most 64 KiB, kept 90 days) in one transaction, so a repeat returns the stored answer without running fn; a keyed success that did not use `ReplayTx`, and a second `ReplayTx` in one keyed call, are answered `internal`; any other call carrying the header is refused `idempotency_key_not_supported`, except on a method marked `own_idempotency_key` (v1.5.1), whose handler gets the header as sent and whose `ReplayTx` is a plain transaction |
| `go/principal/`, `go/acl/` | The caller type; `roles.yaml` (roles, scopes, service permissions; v1.4: `resource_types` with `deny_as_not_found`, `grant_only` and `exclusive`; v1.9: a role's `description`) and its generated role migration, assignments, per-resource grants (v1.4: `GrantTx`, `UngrantTx` and `ActiveHolders` inside the caller's transaction, and the tenant's pre-change hook's `Change`), and the `Authorizer` the chain asks, read from the database on every call |
| `go/identity/`, `go/session/` | Identity sources (`identity/local/`: argon2id passwords) and user lookup by `(issuer, subject)`; sessions and personal access tokens stored as SHA-256 hashes; the session authenticator accepts a session only beside the internal token (`rpc.InternalTokenAuthenticator`, the one source of the internal service principal) |
| `go/identity/sessionsvc/` | `tenantkit.identity.v1.SessionService`, which every tenant's API serves: `SignIn` and `SignOut` for the internal caller (the UI server), `WhoAmI` and `ChangePassword` for any signed-in user, and (v1.4) `ListSessions` and `RevokeSession` for a signed-in session's own sessions; failed sign-ins are limited per client address and per username |
| `go/identity/adminsvc/` | `tenantkit.identity.v1.AdminService` (users and roles, behind `tenantkit_users:read` and `tenantkit_users:manage`) and `AccessTokenService` (a signed-in user's own tokens); mutations need a session, never a service or an access token, and write one audit line each |
| `go/useradmin/` | The user-administration operations the admin CLI and `AdminService` share; a disable or role revocation that would leave no enabled user holding `tenantkit_users:manage` is refused |
| `go/admincli/` | The `admin` verbs: `create`, `list`, `disable`, `enable`, `reset-password`, `assign`, `revoke`, `grant`, `ungrant`, `token create`, `create-external` and `link` (a user whose roles come from an external issuer's groups), `unlink` and `relink` (v1.3); with `directory`, `recheck`, `held-pass list`/`apply` and `pending-cleanup list`/`apply`/`cancel`/`suspend`/`resume`, which a process without the directory's settings refuses, naming the running API container; passwords on stdin only |
| `go/directory/` | `directory: {ldap: true}` (v1.3): role refresh on session use and in a capped periodic pass, the 24-hour bound, held passes, and the delayed role-loss cleanup that calls the tenant's `api/internal/hooks.RoleLoss` a day after a confirmed loss (spec 2026-12-09 decision 20, decision 26) |
| `go/importer/` | The one-time import (`IMPORT_FROM`): the guard, the lock, copy, identification, `Import` and `Check` in one transaction and the marker, refusals by code; the identity helpers (`ImportUsers`, `CheckUsers`, `ImportGrants`, `CheckGrants`, the rename rule `RenameUsername`, whose renames `<name>-api migrate --import-check` and `--import` print for a `UserSource`, `renamed: <legacy username> -> <kit username>` in import order) and, with `directory`, the directory pre-flight (`DirectoryPreFlight`; `<name>-api migrate --import-check --directory`) |
| `go/mcp/` | MCP: the RPCs marked `mcp_tool` served over Streamable HTTP (official Go SDK), each call dispatched in process as a Connect call through a chain whose rules hold the tool methods only; the listener's guard (401, 403, 503) with personal access tokens (`PATVerifier`) or OAuth access tokens (`OAuthVerifier`: RS256 `at+jwt`, exact issuer and audience, a required scope, JWKS from the issuer's discovery document, roles from `groups` or userinfo, protected-resource metadata) |
| `go/store/`, `go/migrate/` | The database: SQLite as one writer and a read-only pool (`store/sqlite/`), or PostgreSQL as one small pool that works through PgBouncer's transaction mode (`store/postgres/`, imported by a service that uses it; for a host that is not a loopback address or a Unix socket it accepts only `sslmode=verify-full`, and `verify-ca` with a CA file, and refuses `disable`, `allow`, `prefer` and `require`, so every remote server must prove who it is; use `verify-full` with `sslrootcert` naming the CA file and connect by a name in the server's certificate, since an IP address needs `verify-ca` or a certificate listing it; `verify-ca` checks no name, so without a CA file it would trust any publicly issued certificate and is refused; pgx treats `require` with a CA file as `verify-ca`, which is accepted; a CA file found through `PGSSLROOTCERT` or at `~/.postgresql/root.crt` counts as `sslrootcert`; `sslrootcert=system` means `verify-full` against the system's trust store, only for a server whose certificate a public CA issued; rotating the CA means a new file and a restart of each service); `ErrorClass` names an error for a log without its text, which can quote a stored value; `store/storetest/` gives a test a new database of either. The runner applies numbered SQL files from independent streams, each with its own version row; `migrate/kit/` is the kit's own stream, in both dialects, run before the tenant's |
| `go/app/`, `go/config/`, `go/health/` | Entry point (`serve`, `admin`, `migrate`; a server with a `TLSConfig` is served over TLS), environment loading, `/healthz` |
| `go/internal/refsvc/` | Reference service the kit's own tests run against, served in memory; its generated code is committed under `gen/` |
| `codegen/Dockerfile` | The codegen image: buf and every plugin, pinned once (`protoc-gen-es` by `codegen/package-lock.json`). Its Go, Node and buf versions are the kit's: a workflow, template or `go/scaffold` constant that names another fails `TestToolVersionsFollowTheCodegenImage` |
| `go/cmd/tenantkit/`, `go/scaffold/` | The scaffolder: `tenantkit new`, `add`, `check`, `upgrade`, `gen`; templates under `go/scaffold/templates/`, the edge manifest schema vendored under `go/scaffold/edgeschema/` |
| `ui/packages/tenant-kit-server/` | `@hom3lab/tenant-kit-server`, the SvelteKit server side of a tenant UI: environment, origin check, session cookie, the typed Connect client (`api.anonymous()`: no credential, for `ui.public_paths` pages, so only `public` methods answer), sign-in and health routes, and `offlineRoutes`, the `/offline/identity` and `/offline/outbox` handlers that replay an outbox's entries with the session's authority; its generated code is committed under `src/gen/` |
| `ui/packages/tenant-kit-ui/` | `@hom3lab/tenant-kit-ui`, the design system's tokens, themes, components and screens (`SyncStatus` and `SyncSheet` for offline screens), and `@hom3lab/tenant-kit-ui/offline`, the browser's local store and outbox (`openStore`, `createOutbox`, the cached identity) |
| `ui/design-system/` | The design system every tenant UI follows (spec 6.6), adapted from the source design system its `SOURCE` names: rules (`DESIGN.md`), the components `@hom3lab/tenant-kit-ui` exports with their sizes (`COMPONENTS.md`), flows (`PATTERNS.md`), the palette, a tenant's only visual input (`PALETTE.md`), the checks (`VERIFICATION.md`) and the rules for a UI change (`AGENTS.md`); `SECTIONS.md` maps every source section to the one that carries it. `tenantkit` vendors the documents into a tenant's `.agents/design-system/` as kit-owned files, from copies under `go/scaffold/templates/base/kit/.agents/design-system/` that a test holds equal; the `add-screen` skill teaches them. `ui/packages/tenant-kit-ui/tests/design-docs.node.test.ts` holds every component they name to an export and every export to a mention, keeps tenant domain words out and checks the section map |
| `testdata/configs/` | The covering set of `tenantkit.yaml` files that CI generates tenants from: 28, four of them for v1.3's keys (`api-ui-local-sso-v13`, `api-mcp-sso-bind`, `api-ldap-postgres-directory`, and `api-ui-local-screens-off` with both `ui` screen switches off; `api-ui-local-sso-v13` switches off only the token screen) one for v1.4's (`api-ui-local-sso-v14`, with tenant-owned files laid over it from `testdata/overlays/`) and two for `ui.offline` (`api-ui-local-offline`, `api-ui-sso-postgres-offline`); `go/scaffold/coverage_test.go` requires every key added since v1.0.0 in one |
| `testdata/session-tokens.json` | Valid and invalid session tokens; `go/session` and `tenant-kit-server` are both tested against it |
| `testdata/refusal-wire.json` | A refusal with every detail, as `go/rpc`'s `Refuse` sends it on the Connect wire; `go/rpc` and `tenant-kit-server`'s `refusalOf` are both tested against it |
| `scripts/generated-ui-smoke.sh` | Kit CI only: builds and tests a throwaway generated copy's UI against this checkout's packed UI packages (it rewrites that copy's `ui/package.json`); `--legacy-roles` first strips user administration and scopes from its `roles.yaml` and requires those tests to skip, and `--all-role-sets` runs the generated role set and each edited one from one install, the layout specs (`a11y`, `targets`, `palette`) and the visual baselines under the generated and legacy role sets only; refuses a git work tree, as `scripts/generated-ui-smoke-test.sh` checks |
| `scripts/kit-ui-packages.sh` | Kit CI only: points a throwaway copy of a tenant's `ui/` at this checkout's packed UI packages; `generated-ui-smoke.sh` and `reference-tenant.sh` call it |
| `testdata/reference/`, `scripts/reference-tenant.sh` | The reference tenant (spec 6.6): `api-ui-local-sso` with tenant-owned demonstration pages, every state of every page compared with its kit-owned baseline at zero differing pixels, and checked by axe, in the pinned Playwright image's Chromium. `--update` writes the baselines, by hand only. `testdata/reference/README.md` has the states, the masks and how to update; `scripts/reference-tenant-test.sh` is its self-test |
| `scripts/generated-tenants.sh` | Kit CI only: generates a tenant from each configuration it is given (testdata files, or a range of `tenantkit cross-product`) and runs the tenant's own CI steps and smoke test on it, one after the other on warm caches. A failing or timed-out configuration does not stop the rest; tenants whose files are the same but for `tenantkit.yaml` run the long steps once, and the summary says which. A tenant's UI tests run under the generated role set; under the four edited ones as well once per distinct `ui/` tree and role set, at the indices `tenantkit cross-product role-sets` lists or, in `ci.yml`, at the covering configurations `scripts/role-set-configs.sh` lists (`scripts/generated-tenants-test.sh` and `scripts/role-set-configs-test.sh` check those decisions with the steps replaced) |
| `scripts/ci-verdict.sh` | Kit CI only: `ci.yml` records each commit tree every job of it passed, as an artifact named after the tree, and a later push of the same tree (main after a merge that left the pull request's merge commit unchanged) skips every job but `green` (the `CI Gate` check) and stays green. Only a green run of `ci.yml` for the head of the pull request GitHub lists as merged into the pushed commit is believed, and any doubt runs everything (`scripts/ci-verdict-test.sh`). A change under `docs/` only skips the same jobs: a pull request's, or a push's onto a commit whose own push ran green; it records no tree. `README.md` is not such a change (`go/internal/docs` reads it). Pushes to `main` share one concurrency group: while one runs, only the newest waiting one is kept, so a burst of merges runs its first and last commits |
| `skills/` | The agent skills of spec 6.11: `setup-tenant`, `add-rpc`, `add-role-or-permission`, `add-migration`, `add-mcp-tool`, `add-screen`, `add-part`, `configure-identity`, `platform-manifest`, `release`, and `add-offline-screen` (spec 2026-12-15 §7); each says when to use it, the commands to run and the check that proves the work. `tenantkit` vendors them into a tenant's `.agents/skills/` as kit-owned files (`.claude/skills` links there), from templates under `go/scaffold/templates/base/kit/.agents/skills/` that `go generate ./scaffold` (in `go/`) writes from them, never edited by hand: after a change to a skill, run it and commit both, and a test fails on a template it would write differently; `go/scaffold/skills_test.go` resolves every command one cites against `tenantkit` and the covering set's generated repositories |
| `.github/workflows/release.yml`, `scripts/release.sh` | Run by hand with a version on `main` after green CI: pushes the codegen image once it lints the commit's proto, publishes both npm packages by trusted publishing, tags `vX.Y.Z` and `go/vX.Y.Z`, then creates the GitHub Release with generated notes. The input `commit` (a full SHA) releases a commit of `main` behind its head, so `main` may move while cross-product runs; the scripts are always those of `main`'s head. Resumable on its commit: each step skips an artefact this commit already published and refuses one of another commit (`scripts/release-test.sh` checks those decisions against fakes). It refuses a commit without a green `ci.yml` run of its push to `main` and a green `cross-product.yml` run dispatched on `main` at that commit: dispatch that workflow on `main` first and wait for it (about an hour; up to two when runners are busy) |
| `.github/workflows/platform-drift.yml` | Weekly: red while the newest `davcs86/homelab-platform` release changes the manifest schema, `scripts/tenant_model.py` or `roles/stack/templates/compose.yml.j2` since the release `go/scaffold/edgeschema/SOURCE` records (`scripts/platform-drift.sh`); re-read them, update `go/scaffold/edgerules.go` and the vendored schema, then `SOURCE` and `edgeRulesRelease`, in one pull request |
| `.github/workflows/cross-product.yml` | Dispatched by hand on `main` for a commit about to be released, never on a push: generates every configuration of the full cross product of `tenantkit.yaml` choices (`tenantkit cross-product count`, 416 today) and runs it through `scripts/generated-tenants.sh`, as `ci.yml` does per covering configuration. One job builds the codegen image for all; `tenantkit cross-product plan 60` splits the configurations into 60 batches of about equal weight, 20 at a time, through `.github/workflows/generate.yml`. A batch never ends between two configurations that render the same code (a tenant and its twin under the other exposure), so each such code runs its long steps once in the whole run. It takes no input, so no run covers less than the whole product; one run at a time. A batch re-run more than a day later fails for want of the image: dispatch a fresh run |

A method without an `access` option fails code generation.

## Tests

```sh
cd go
gofmt -l .
go vet ./...
go test -race ./...
```

The kit's suites run once per driver (`internal/kittest`). The PostgreSQL pass needs a server whose role may create
databases, named by `TENANTKIT_TEST_POSTGRES` (a connection string); unset, it is skipped and says so, and under CI
(`CI` set) it fails instead.

The scaffold tests generate and test real tenant repositories: they need `buf`, `protoc-gen-go`,
`protoc-gen-connect-go` and `protoc-gen-es` on `PATH` at the versions in `codegen/Dockerfile` (`protoc-gen-es`:
`npm ci --prefix codegen`, then `codegen/node_modules/.bin`), and network access for Go modules and the
protovalidate dependency.
`TestGeneratedRepoBuildsAndTests` builds and tests every covering configuration; `TENANTKIT_TEST_BUILD_CONFIG` (a
file name in `testdata/configs/`) narrows it to one, which CI's `go` job does because its `generate` legs run the
same steps on all of them.

The UI packages (from `ui/`, Node 24 and pnpm):

```sh
pnpm install --frozen-lockfile
pnpm check && pnpm lint && pnpm test && pnpm build
```

## Generating a tenant

To start an app, use [`homelab-tenant-template`](https://github.com/davcs86/homelab-tenant-template), which holds the newest kit's
skills. To generate one from this checkout:

```sh
go -C go run ./cmd/tenantkit new --config ../testdata/configs/api-local.yaml --kit-path "$PWD/go" /tmp/reports
```

`tenantkit.yaml` names the tenant's `repository` (for example `github.com/<owner>/<name>`, also its Go module path
unless `module` is given) and `image.registry` (for example `ghcr.io/<owner>`; the API image is
`<registry>/<name>-api`, the UI image `<registry>/<name>-ui`, unless `image.repositories` names an image's
repository, as in `{api: ghcr.io/<owner>/<repo>}`, with no tag or digest). `--kit-path` points the tenant's `go.mod` at this checkout, to try a kit change before its release; a tenant to keep is
generated without it. `tenantkit new` ends by running
`tenantkit gen`, which uses the codegen image `ghcr.io/davcs86/homelab-tenant-kit/codegen:<kit>`. Without `--kit-path`,
`new` reads that image's digest from the registry and writes it to `tenantkit.yaml` as `codegen_digest`, and `upgrade`
does the same when it moves to another version or finds none (it removes the key while `go.mod` replaces the kit module); `tenantkit gen`
and the tenant's CI then run the image by that digest. Set
`TENANTKIT_CODEGEN=local` to use `buf` and the plugins on `PATH` instead. Inside a tenant the scaffolder runs as
`go tool tenantkit`, pinned by the tenant's `go.mod`. Files whose first line (second after a shebang or a front matter's opening `---`, as in
a vendored skill) is `tenantkit: generated, do not edit` belong to the kit; `tenantkit.sum` records them, and `add` and `upgrade` refuse to
run when one was edited. Every other file, including `platform-tenant.yml` and `AGENTS.md`, is written once and never touched again; the kit's
rules for agents live in the kit-owned `.agents/tenantkit.md`, and its skills in the kit-owned `.agents/skills/`. `add` prints the manifest entries a new part needs, and
`check` fails until `platform-tenant.yml` holds the entries of every configured part. A generated API serves
the kit's `SessionService`, `AdminService` and `AccessTokenService` beside its own service, through the same chain; `AUTH_MODE` decides whether password
sign-in is open.

Optional keys, each left out for the tenant kit v1.0.0 generated (the `setup-tenant` skill lists them with what proves
each): `ports: {api, mcp, ui}` (8080, 8081, 3000; 1024–65535, all different, `mcp` and `ui` only with their part)
reach `main.go`, `EXPOSE`, the manifest and the smoke and end-to-end scripts; `listeners: {<name>: <port>}` declares
the tenant's own listeners, which its tenant-owned `api/internal/listeners/listeners.go` must return exactly or
`serve` refuses to start; `mcp: {max_connections, advertised_scopes, wire, server_name}` (no cap, none, `connect`)
shapes the MCP listener; `image.repositories: {api, ui}` replaces `<registry>/<name>-<key>`; and `backup: false`
leaves the SQLite backup entry out of the manifest (refused with `store: postgres`). v1.3 adds `bind:
{<listener>: <VARIABLE>}` (each listener's bind address from a named variable: unset or empty means all interfaces,
an IP address or `<IP>:<port>` binds there, and `{env, when_unset: off}` leaves a tenant listener unstarted while
unset), `store_options: {secure_delete: true}` (SQLite only), `audit: {usernames: hashed}` (refused sign-ins audited
with an HMAC of the username keyed by `AUDIT_KEY`), `directory: {ldap: true}` (below) and `ui: {user_screens,
token_screen}` (`false` leaves out the kit's user and role screens, or its token screen); `api/acl/roles.yaml` may
declare `service_classes`, whose callers authenticate to the tenant's own listeners with `SERVICE_KEYS` (never to a
Connect listener): the tenant passes it in the manifest only, and `scripts/smoke.sh` and `scripts/ui-e2e.sh` give the
API they start a throwaway key of each class, read from `roles.yaml` when they run
(`tenantkit roles service-classes` lists them), unless `SMOKE_ENV` or the environment gives one. v1.4 adds `sessions:
{ttl, sliding, touch_interval, roles}` (12 hours and fixed unless set: a lifetime per role, the shortest of a person's
roles winning, and sliding sessions touched at most once per interval, the UI cookie following), `acl:
{one_role_per_resource: true}` (a unique index on grants, from the kit's own migration stream
`kit_one_role_per_resource`), `ui: {public_paths}` (the app's own paths an anonymous visitor reaches, exact or ending
in `/*`; v1.4.2 adds `e2e_role`, the role the kit's end-to-end tests sign people in with when they need one without
user administration; v1.9 adds `product_name`, the name people read) and `admin_cli: {unlink: false}` (`admin unlink` refuses); `api/acl/roles.yaml` may declare `resource_types`
(`deny_as_not_found`: `NotFound` for a resource the caller holds no grant on, the same as for one that does not exist),
`grant_only` (a role only a grant gives, to a holder of a listed role) and `exclusive` (pairs no one holds together;
holding both is holding neither). `ui: {offline: true}` (below) gives the tenant screens that work with no connection; it
needs the `ui` part and is set at `tenantkit new` only. The `setup-tenant`, `configure-identity`, `platform-manifest`,
`add-role-or-permission`, `add-rpc` and `add-screen` skills describe each. Two more tenant-owned files,
`api/internal/tasks/tasks.go` (background tasks and health checks joining `/healthz`) and
`api/internal/legacy/import.go` (the one-time import from `IMPORT_FROM`, with `<name>-api migrate --import-status`,
`--import-check` and `--import`), are written once with a default that does nothing, by `new` and, when absent, by
`upgrade`; so is `scripts/smoke-contract.sh`, the method, scope and MCP tool `scripts/smoke.sh` calls, the sample's
until the tenant names its own. v1.4 adds `api/internal/hooks/prechange.go` (the pre-change hook, run first inside
the transaction of a disable, an assignment, a revocation, a grant, an ungrant and a last-identity unlink; its error
aborts the change) and, with `ui`, the slots `ui/src/lib/slots/Layout.svelte`, `account.ts` and `handle.ts`, written
the same way; v1.4.2 adds `api/internal/hooks/usercreated.go` (the user-created hook, run last inside the transaction
of every user the kit creates; its error fails the creation; v1.5.2: for a user made with `admin create-external`, in
the transaction of their first sign-in through the issuer, with the roles their groups give, whose error fails that
sign-in; kit migration `0008` marks such a user until then, and users created before v1.5.2 are not marked) and
`.github/workflows/tenant.yml` (the tenant's own CI jobs, a reusable workflow `ci.yml` calls and its `CI Gate` job
needs). From v1.4.2 every Connect handler built with
`rpc.NewHandler` reads at most `rpc.MaxRequestBytes` (1 MiB) of a request and refuses more with `resource_exhausted`,
before any credential is read (the generated `TestEveryMethodRefusesAnOversizedBody`). In `api/acl/roles.yaml`, `retired_roles` lists roles to delete with their rows; dropping a role that still
has rows without it stops the start. `scripts/upgrade-from-test.sh <git-ref> <config>` (CI's `upgrade-from` job, from
`v1.0.0`) generates a tenant at the ref, upgrades it with this checkout and requires its tenant-owned files unchanged
but for those added since the ref, and the tenant green.

`identity` lists the sources compiled in: `local` (passwords), `sso` (the platform's OpenID provider) and `ldap` (the
platform's LDAP directory). One run-time setting, `AUTH_MODE`, chooses among them, with the owner's apps' values:
`local` (password sign-in: local passwords, the directory's, or the local password first and then the directory's),
`oidc` and, with both kinds, `both` (the default with both; otherwise the one kind's mode). With `sso`, the UI server is the relying party
(`@hom3lab/tenant-kit-server`'s `createOidcFlow`, routes `/auth/login`, `/auth/callback` and `/auth/link`) and hands the
person it proved to the API's service-only `CreateOIDCSession`; the login page shows the password form, the SSO button
or both. `identity: [sso]` alone generates no password form, password change, user creation or password reset; the
admin CLI still disables users and links identities. Where the users screen offers no Add user (no `local` source, or
`AUTH_MODE` `oidc`), it says under its title that people are added in the directory's groups `<tenant>` and
`<tenant>-<role>`, and how their account then appears (v1.5.4). Roles come from the provider's groups `<tenant>-<role>`, re-read
at every sign-in through it; without `directory`, a change reaches every session of that person at their next
sign-in, and nothing syncs in the background. With a directory source (`sso`), `tenantkit check` refuses a role in `api/acl/roles.yaml` that the
platform would refuse as a group name: it must match the tenant-name pattern and be at most 32 characters.

With `ldap`, the API proves a password by binding to the directory as the person (`go/identity/ldap`), after finding
their one entry `uid=<username>` under `ou=people` as the tenant's read-only service account, which also reads their
`memberOf`. The platform sets `LDAP_URL`, `LDAP_BASE_DN`, `LDAP_BIND_DN`, `LDAP_BIND_PASSWORD` and `LDAP_CA_FILE`.
Transport: `ldaps://` only, the certificate verified against `LDAP_CA_FILE` with its host name and no way to skip it;
`ldap://` only to `localhost`, `127.x.y.z` or `[::1]` as written (tests); no StartTLS; anything else stops the API at
start-up, naming the setting. The service account can read every person and group in the directory, not only this
tenant's. Roles map from `<tenant>-<role>` groups exactly as for single sign-on, counted only for a member of the group
named after the tenant, and the person is admitted through the same decision (`useradmin.Admin.Admit`), so
`external_accounts`, the lock-out guard, disabled users and auditing behave alike; the identity is (`ldap`, the
person's `entryUUID`). Membership in the tenant's group is read before any bind: a person outside it is never bound
as, gets the wrong-password answer whether the password is right or not, and an account linked to them loses its
roles (audit outcome `not_in_tenant`); with nothing linked, that path only reads. An entry without `memberOf` reads as
outside the group: right for the platform's directory, whose service account sees `memberOf`, but on a directory that
hides it every sign-in is refused and linked accounts lose their roles. The service account's own entry is never taken
for a person, however `LDAP_BIND_DN` spells it (its `entryUUID`, read through the service bind at first use, or else
its `uid` against the bind DN's first value): while that id is unread, or on a directory without one, a person whose
`uid` equals the first value of `LDAP_BIND_DN` is refused; on the platform's directory only the service entry matches. A wrong password,
an unknown username, a username several entries hold and a person outside the tenant get one answer, never sooner than
500 ms after the attempt began, the store's work for an outsider included. The floor hides how long the decision took (an unknown name is answered
without a second bind); it does not hide a directory slower than 500 ms, nor the answer itself, which other limits
bound: 5 failures per minute per address and per username. A directory that cannot answer gets a distinct "sign-in is
unavailable" (Connect `unavailable`), changes nothing, and is logged (WARN) with the kit's reason and the kind of
failure, never the directory's own text; a sign-in the client cancels is only audited and logged at INFO. The attempt leaves the failure count only when no password was checked for it.
Every refused sign-in is audited with the attempted username (its first 64 bytes, escaped), so a password typed into
the username field is recorded; a throttled username or address is audited once per minute. Each directory operation has a 5 s limit (dial, bind, search), each sign-in holds at most one
connection at a time, and at most 8 sign-ins use the directory at once (others wait up to 5 s, then get the
unavailable answer). Without `directory`, sessions are not refreshed: roles change at the next sign-in attempt, as for
single sign-on, and no API call reaches the directory; a person removed from the directory keeps their sessions and access tokens until
then. `scripts/ldap-integration-test.sh` runs the source against the platform's pinned image
(`lldap/lldap:v0.6.3-alpine-rootless`, digest in `go/scaffold/render.go`), which an LDAP tenant's smoke and end-to-end
scripts also start through its `scripts/directory.sh`.

### Role refresh from the directory (v1.3)

With `directory: {ldap: true}` (with `sso` or `ldap`; refused with `mcp` in v1.3) the API reads the platform's
directory in every `AUTH_MODE` and re-reads each directory user's roles there: on session use (an answer cached for 2
minutes, never capped) and in the kit task `tenantkit-directory` every 5 minutes. A person is resolved by the stored
`entryUUID`, else by `sso-sub` (their OpenID subject, which the platform writes), else by the directory user id
recorded at sign-in, never by the app's username. Out of `sso_people`, out of the tenant's group or in no role group
takes every role; a once-resolved entry that is gone counts only with a passing sanity probe in the same pass. A pass
that would revoke more than max(2, 10% of directory users) is held, revokes no one, and is applied by the owner with
`admin held-pass apply`. Without a successful check, the last roles stand for 24 hours counted from the last
successful directory check (else the last sign-in or the import), then the sessions end. Every role change ends the
person's sessions. A loss's cleanup runs a day later (`tenantkit-cleanup`), only when a fresh check still confirms it,
through the tenant's role-loss hook (`api/internal/hooks/roleloss.go`, a no-op until the tenant writes one); disable
and a last-identity unlink run the hook at once in their own transaction. Limits: LLDAP's `isVisible: false` does not
hide `sso-sub` over LDAP (the read-only account reads it); the 24-hour bound counts from the last successful directory
check; and a person outside `sso_people` who signs in with a directory password loses their roles at the next check.
The import's directory pre-flight (`go/importer`) resolves every enabled imported directory user before the marker:
`directory_unavailable` (retried at the next start) or `directory_mismatch`, with counts only.

### What this needs from the platform

- Role groups and the `groups` claim (homelab-edge pull request #189, merge commit `bf8e5f1`): a manifest's top-level
  `roles` makes the platform create one directory group `<tenant>-<role>` per role, and `groups: true` on an `oidc`
  client releases the `groups` claim to that client (a web client in its ID token and userinfo, an MCP client in its
  access token only). The vendored schema (`go/scaffold/edgeschema/`, `SOURCE` names the commit) decides whether a
  generated manifest carries them: since `bf8e5f1` an SSO tenant's `platform-tenant.yml` lists every role of its role set and
  asks for `groups` on its web and MCP clients. Generated against a schema without them, it carries neither and its
  `.agents/tenantkit.md` says what to add by hand. `tenantkit check` prints a notice, without failing, when the schema
  supports the keys and the tenant's own `platform-tenant.yml` lacks them.
- The access group: the platform's provider admits a person to a tenant's clients only when they are in the group
  named after the tenant. The kit does nothing about it; without a role group as well, the kit refuses the person.
- The directory account (`ldap`, since homelab-edge `09ce0ce`; the kit vendors platform release `v0.3.0`): an LDAP tenant's
  `platform-tenant.yml` sets the top-level `ldap: true` and nothing else for the directory. The platform then gives the
  service keyed `api` its read-only account and sets `LDAP_URL`, `LDAP_BASE_DN`, `LDAP_BIND_DN`, `LDAP_BIND_PASSWORD`
  and `LDAP_CA_FILE` itself (the CA at `/etc/ssl/ldap-ca.pem`); it refuses a manifest that sets one of them or mounts
  that file, and so do `tenantkit check` and the manifest test. `tenantkit check` fails until the tenant's manifest holds
  `ldap: true`. The platform's owner adds the tenant's directory link in the platform's registry.
- What the platform refuses, `tenantkit` refuses first where the tenant's own files show it (`go/scaffold/edgerules.go`,
  read from the platform's model at the vendored commit; a test fails when another schema is vendored without
  re-reading it): a tenant named after the platform's core (`edge`, `headscale`, `caddy`, `gatus`, `ntfy`, `lldap`,
  `authelia`, `default`) or a word YAML does not read as a string (`null`, `true`, `false`, `yes`, `no`, `on`, `off`);
  a URL path outside letters, digits and `. _ ~ / -` (a rate limit's `paths` may add `*`); a declared `pattern` over 256
  characters, with `{,` or an inline flag group, or with a repeated group holding an alternation or a variably counted
  atom. Only the platform can check what depends on its instance: another tenant's names and those derived from
  them (OIDC client ids, probe names, secret keys, volumes, the directory account, groups), hostnames, host ports,
  subnets, rate-limit zones, the registry entry and its links, image pins, secret values, and how long a pattern
  takes to match. For patterns `tenantkit` applies only the platform's early shape rules; the platform's guarantee is
  its one-second limit on each match, which only it applies.
- The `groups` scope for MCP: an MCP client must ask for `groups`; the API's protected-resource metadata and its
  challenge list it beside the tenant's scope, and a token without it is refused.

With `ui` in `parts` (`tenantkit new`, or `tenantkit add ui` later), the tenant gets a SvelteKit app in `ui/` on
`@hom3lab/tenant-kit-server` and `@hom3lab/tenant-kit-ui`, pinned in `ui/package.json` at the kit version (`check`
holds them there, `upgrade` moves them): sign-in, sign-out, account and home pages, user administration (`/admin/users`, `/admin/roles`, shown to holders
of `tenantkit_users:read`; with `sso`, Unlink single sign-on and Change single sign-on, `/admin/users/<id>/relink`, for
each user who signs in through the provider) and the person's access tokens (`/account/tokens`), each left out by
`ui: {user_screens: false}` or `{token_screen: false}`, `/healthz` and `/healthz/api`, `/api/session` (who is
signed in: the username, or 401),
its end-to-end and visual-test setup (`scripts/ui-e2e.sh`), an image (`ui/Dockerfile`, `scripts/ui-smoke.sh`),
TypeScript for the tenant's contracts in `ui/src/lib/gen/`, and the manifest's `ui` image, route and service. The
UI is the only routed service; the API stays unpublished. `ui/pnpm-lock.yaml` is the tenant's, written by its first
`pnpm install`; `ui/README.md` lists a tenant's first-run steps. A tenant runs its UI tests from `ui/` with
`pnpm check` and `pnpm test:e2e`, against the published packages. `signIn` and `ssoSignIn` in `ui/e2e/env.ts` wait
for the tenant's landing, wherever it is, with a session (v1.5.2: they no longer require `/`), on the origin the
sign-in started on, so they work in a context a test points at a UI of its own (v1.5.3; `scripts/ui-e2e.sh` starts
a second UI on `E2E_SECOND_ORIGIN` for `auth.spec.ts` to show it); a test asserts the landing it expects. Upgrading to a kit whose packages name the cookies `__Host-<app>_session` and
`__Host-<app>_oidc` (they were `__Secure-`) signs everyone out once: the browser's
old cookie is no longer read.

With `ui: {offline: true}` (spec `docs/superpowers/specs/2026-12-15-offline-shell-and-outbox-design.md`), set at
`tenantkit new` and refused by `check` and `upgrade` in a tenant generated without it, the kit owns the UI's service
worker (`ui/src/service-worker/`; the tenant's own worker code goes in the slot `ui/src/lib/slots/worker.ts`) and its
offline shell. Pages under the route group `ui/src/routes/(offline)/` are client-rendered and take no data from the
server (`check` refuses a server file there); they load from the worker with no network, keep their data in a
per-person IndexedDB database (`@hom3lab/tenant-kit-ui/offline`) and queue writes in an outbox. The outbox sends them
in order, at most 50 entries and 56 000 bytes a batch (an entry at most 48 000), to the kit's `/offline/outbox`
route, which replays each with the session's authority to an RPC marked `(tenantkit.auth.v1.replay)`; the handler
writes inside `rpc.ReplayTx`, so each is applied once. An entry the API refuses stays on the device until the person
discards it; one that fails on the server five times in a row is stuck and blocks the queue; network failures never
count. `SyncStatus` in the shell header and the sync sheet (`/offline/sync`) show where changes are. The UI's route
needs `body_limit: 64KB` or more in `platform-tenant.yml`. Tenant-owned and written once:
`ui/src/lib/offline/collections.ts` (collections, schema version, the sheet's names, the applied handlers),
`ui/src/lib/offline/app.ts`, the worker slot, the icons under `ui/static/icons/` (the smallest is `/favicon.ico` too), and the sample's items pages and
`ui/e2e/offline-items.spec.ts`. Known limits, stated in the generated `ui/README.md` too: what the device keeps is plaintext in the browser profile; the browser may evict unsent changes;
a browser without service workers (some iOS web views, Bluefy for one) gets no offline shell, so pages need the
network to load, though the outbox works once a page is open; Chrome on Android runs no timers while the app is
hidden. The `add-offline-screen` skill adds a screen.

With `mcp` in `parts`, the API serves a second listener on `ports.mcp` (8081 by default) with `/mcp` and an
unauthenticated `/healthz` (the store check) only, and the manifest routes it (`routes.mcp`, `kind: mcp`, a 1 MiB body
limit equal to the listener's cap); the internal listener, `ports.api` (8080), stays unrouted. Arguments are checked
against each tool's input schema before dispatch. `mcp.max_connections` caps the requests in flight (a plain-text 503
above it; under `wire: compat` also the open connections, as uvicorn's `limit_concurrency` counts them),
`mcp.advertised_scopes` (with `sso`) lists more scopes in the metadata and challenge without requiring them, and
`mcp.wire: compat` with `server_name` serves the MCP Python SDK 2.3.0's wire, pinned by goldens under
`go/mcp/testdata/compat/`. Its tools are
the contract's methods marked `mcp_tool` (the sample `ListItems` is one), each a call through the same chain to the
same service method. Without `sso` among the identity sources the listener accepts personal access tokens only;
with `sso` OAuth access tokens from `MCP_OAUTH_ISSUER` for `MCP_OAUTH_RESOURCE`, and personal access tokens too only
with `MCP_ACCEPT_ACCESS_TOKENS=true`. An OAuth token must carry the tenant's scope and `groups`: the
protected-resource metadata's `scopes_supported` and the `insufficient_scope` challenge name both, so a client that
discovers its scopes asks for `groups`. Groups come from the access token; userinfo is asked only for a token
granted `openid`, which an MCP client at the platform's provider never is. A token granted `groups` that carries no
`groups` claim (or `null`) gets the no-account 403, not `insufficient_scope`, which would only send the client to
authorize again; it records nothing, and the API logs it with the reason `no_groups`, apart from `no_account`. A
present claim, even an empty one, decides. Web sign-in follows the same
rule: with no `groups` from the ID token or userinfo the UI server refuses (reason `no_groups`) without asking
the API.

`external_accounts` in `tenantkit.yaml` (`provision`, the default, or `existing`) becomes the API's
`EXTERNAL_ACCOUNTS` default and governs every external identity source (SSO sign-in and OAuth on MCP), through one
decision (`useradmin.Admin.Admit`). The issuer's groups map to roles only when named `<tenant>-<role>` for a role in
`api/acl/roles.yaml`; every other group is ignored. With `provision`, a person the issuer vouches for whose
(issuer, subject) no user holds gets a user only when they hold at least one such group: named by
`preferred_username`, with no password. The name is lowercased and must then match the local username pattern
(`identity.UsernamePattern`). No role group, a missing or non-matching name, or a name a user already has is
refused and nothing is written. With `existing`, an operator creates such users with `admin create-external` or
links an existing one with `admin link`. A disabled user is refused in both modes, whatever the issuer says.

Trust under `provision`: any person the configured issuer puts in one of the tenant's role groups creates an
account at their first sign-in that names them, and the kit applies no cap or rate limit to that. A tenant that does
not accept this sets `existing`. The platform's provider names nobody in an MCP access token (no
`preferred_username`, and no userinfo without `openid`), so there MCP never creates an account: a person signs in once
through the web app, or an operator runs `admin create-external`; until then MCP answers 403 with that remedy. Every
no-account refusal (unknown, disabled, or holding no role group) shares that body; other refusals have their own. A provider that puts `preferred_username` in the access token provisions on first MCP
use. `OIDC_ISSUER` and `MCP_OAUTH_ISSUER` must name the same issuer (users are found by issuer and subject); a
generated API refuses to start otherwise.

A user with an external identity gets roles from the issuer's groups only; assigned roles are ignored
(`acl.UserRoles`). A sign-in through the issuer records the roles its groups map to then, and that user's
sessions and access tokens read them on every call; an OAuth token on MCP carries its own groups and records
none, except for a user it creates. A person removed from a role group keeps the recorded roles in their open
sessions and personal access tokens until their next sign-in through the issuer, or until they are disabled here. A
sign-in (web or MCP) whose groups give no role is refused, and it first clears the roles recorded before.
Where nobody signs in with a password (`identity: [sso]`, or `AUTH_MODE=oidc`), the lock-out guard counts directory
users only, and the admin CLI refuses `create` and `reset-password`, naming why. `admin link` keeps the user's local password, sessions and access tokens, and changes no row but
`identities`: until the user next signs in through the issuer they hold no role.

## Accessible names changed on purpose

Accessible names are the end-to-end tests' selectors (`ui/design-system/DESIGN.md` §10): a tenant's own tests may find
the kit's pages by them. Each change since v1.1:

- **The account menu is gone from the design system's shell.** With `entries`, `AppShell` has no "Account menu for
  {user}" button: Account, Access tokens and Sign out are entries of the Primary navigation (Sign out last, in More on a
  phone). A shell given v1.1's `user` and `nav` keeps the menu.
- **Add user and Reset password for {user} are links,** not buttons, where the routes give the screen `addUserHref` and
  `resetPasswordHref`: their names are kept; they open their sheets, "Add user" and "Reset password for {user}", or
  their pages without JavaScript.
- **Create token is a link,** where the routes give the screen `newTokenHref` (the generated routes do): it opens the
  token's own page, in a sheet named "Create token" with JavaScript, in place of v1.1's form card titled "New token" on
  Access tokens. Before the UX audit (2026-12-23) the link was "New token" and its sheet "New access token".
- **The revoke confirmation is an alert dialog** (`alertdialog`), named "Revoke {token}?" as before.
- **One name from the button to the submit** (UX audit, 2026-12-23): "Create user" is "Add user", as the button that
  opens its form; on the Reset password page of Users, "Set password" is "Reset password". `SetPasswordForm` keeps "Set
  password" elsewhere, and its second field is "Repeat the password" in place of "Confirm password".
- **Sign in with SSO is "Sign in with single sign-on"** (UX audit, 2026-12-23).
- **Every apostrophe is curved** (owner decision, 2026-12-24): the headings "Can’t reach the server", "This screen can’t
  open here" and "This page can’t be shown", and each fixed sentence of `ui/design-system/DESIGN.md` §8.

## Code generation

Through the codegen image, from the repository root:

```sh
docker build -f codegen/Dockerfile -t tenantkit-codegen .
run() { docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/workspace" tenantkit-codegen "$@"; }
run lint
rm -rf go/gen go/internal/refsvc/gen ui/packages/tenant-kit-server/src/gen
run generate && run generate --template buf.gen.googleapis.yaml
```

Without Docker, install buf and the plugins at the versions in `codegen/Dockerfile`, put them,
`go install ./cmd/protoc-gen-tenantkit` (from `go/`) and `codegen/node_modules/.bin` (after
`npm ci --prefix codegen`, Node 24) on `PATH`, and run `buf lint`, `buf generate` and
`buf generate --template buf.gen.googleapis.yaml` (the google.rpc error details for `tenant-kit-server`).

Generated code is committed; CI regenerates it and fails on any difference.

## License

MIT, see `LICENSE`.
