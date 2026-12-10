# Cross-product gate: batched, release-only — design

Date: 2026-12-10. Status: awaiting approval.

## Intent

The full cross product (spec 6.12, 416 configurations) runs on every push to `main` and takes over 4 hours. Seven of
the last eight runs were cancelled by the next push, so the time is spent without producing the green run a release
needs. The gate stays exhaustive; it gets cheaper and runs only when a release needs it.

Measured on run 48400266430 (per job; 416 jobs, 12 at a time):

| | non-UI configuration | UI configuration |
|---|---|---|
| Whole job | 293 s | 686 s |
| Codegen image build (identical in every job) | 102–122 s | same |
| `go run` compiles of `tenantkit` and `staticcheck` | about 28 s | same |
| `go vet` + `go test -race`, cold cache | about 50 s | same |
| Tenant image build | about 27 s | same |
| Playwright `install --with-deps` | – | 36 s, then 2 s on each of 4 more calls |
| Kit UI install, build, pack | – | 4–8 s on each of 5 calls |
| Five end-to-end + visual passes | – | about 48 s each, 23 s of it tests |

## Goals

- All 416 configurations still generated and run through the same steps as today, per released commit.
- One full run takes about 40 minutes (estimate: about 13 runner-hours at 20 jobs in parallel), down from over 4 h.
- No run on ordinary pushes to `main`.
- A failing configuration is identifiable from the run page without reading a whole batch log.
- The batch path is exercised on every pull request, so a release-day run is not the first to find it broken.

## Non-goals

- Reducing the product (pairwise, sampling, dropping the four role-set variants).
- Changing any file a tenant ships, including `api/Dockerfile` (decided: left as is).
- Self-hosted or larger runners (decided: GitHub-hosted only).
- Caching across runs. Full runs are rare, the Actions cache evicts after 7 days, and the only cross-run saving is
  about 90 s of one job per run. (My call; a GHCR layer cache for the codegen image can be added later without
  touching anything else here.)
- Speeding up `ci.yml`'s wall time. Its covering-set jobs move onto the shared script and otherwise keep their shape.

## Anti-goals

- A green verdict that covers fewer than all configurations (a partial or sampled run must never satisfy
  `release.sh verify`).
- One configuration's leftovers changing another's result inside a batch.
- Two definitions of "the steps a generated tenant must pass" that can drift apart.

## Approaches

1. **Build once, reuse everywhere.** One job builds the codegen image; every other job loads it. Lossless; removes
   29% of runner time. Alone: roughly 2–2.5 h at 12 in parallel.
2. **Batch configurations per runner.** Each job runs many configurations in sequence on a warm Go cache, pnpm store,
   Chromium install and Docker base images. Lossless; trades one-job-per-configuration for a summary table.
3. **Run only for the released commit.** Manual dispatch instead of every push.
4. **Run identical code once.** Rendering all 416 configurations shows 208 distinct code trees: the other 208
   differ only in `exposure`, which changes `tenantkit.yaml` and no other file. The 208 UI configurations hold 11
   distinct `ui/` trees. Lossless when keyed on content; halves the work that remains after 1 and 2.
5. *Later, not here:* testing by discipline (the UIs against a mocked API, full-stack runs for a covering set only).
   Faster still, but it changes what the gate proves and the tests a tenant ships; a project of its own.
6. *Rejected:* caching the tenant image (416 distinct images per commit; its `COPY . .` layer almost never hits across
   commits). *Rejected:* a BuildKit cache mount in the tenant's Dockerfile (changes a shipped file for CI's sake).
   *Rejected:* running the gate inline as `release.yml`'s first job (every release, and every resume, would wait).

**Chosen (by the owner): 1 + 2 + 3 + 4, batched results accepted, 20 jobs in parallel, manual dispatch, tenant Dockerfile
untouched.**

## Design

### One script owns the steps

`scripts/generated-tenants.sh <work-dir> (<tenantkit.yaml>... | --indices <first> <last>)` runs, for each
configuration in order (the script makes the `cross-product get` calls for an index range), exactly the steps
`generate.yml` runs today (same commands, same order, including the UI steps and the four role-set variants when the
tenant has a `ui` part). `generate.yml` becomes a thin caller, so `ci.yml` and the cross product share one definition.

Per invocation (once per batch), before the first configuration:

- build `tenantkit` to a binary and use it for the kit-side `cross-product get` and `new` calls;
- build the codegen image only if `docker image inspect` does not find it (so `ci.yml` builds it, the cross product
  loads it);
- on the first configuration that has a UI: install Node dependencies, build and pack the kit UI packages once, and
  install Chromium with its system dependencies once.

`scripts/generated-ui-smoke.sh` gains three opt-in environment switches and keeps today's behaviour without them:
`KIT_UI_PACKS=<dir>` uses packages already packed there instead of installing, building and packing the kit UI;
`KIT_UI_BROWSERS=<file>` records the Playwright version whose Chromium is installed and skips `playwright install`
while the tenant resolves that same version; `KIT_UI_SKIP_CHECK=1` skips `pnpm check` for a `ui/` tree that already
passed it. (`PW_CHROMIUM` is not reused: it also changes which browser the tenant's Playwright runs.) Its
git-work-tree refusal is unchanged and still comes first.

The five UI passes (the generated role set and the four edited ones) run from one invocation,
`generated-ui-smoke.sh <copy> --all-role-sets`: the tenant install and `pnpm check` run once, since `api/acl/roles.yaml`
is no input to either, then each role set in turn runs the end-to-end tests, the skipped-test comparison and the
visual pass exactly as its own step does today. The role sets stay sequential: `roles.yaml` is embedded in the API
binary, so each needs its own build and API process, and the tenant's `ui-e2e.sh` binds a fixed API port. The
single-mode flags remain for running one role set by hand.

### Isolation inside a batch

- Each configuration is generated into `<work-dir>/tenant`, removed afterwards: one path, as a job has today.
- `go clean -testcache` before each configuration: the build cache stays warm, no test result is reused. The tenant's
  own command stays `go test -race ./...`.
- After each configuration: remove the `tenant-api:ci` / `tenant-ui:ci` images and prune BuildKit's cache
  (`docker builder prune -af`). Each tenant build leaves a layer holding a Go build cache; without the prune a batch
  fills the runner's disk. Base images stay.
- Any container a configuration's scripts left running (compared with those running before it started, so the
  PostgreSQL service does not count) is a failure of that configuration and is removed before the next one starts.
- The PostgreSQL service is shared by the batch, as each job has one today; tenant tests create and drop their own
  databases.

### Identical code runs once

After a configuration is generated and its code generation has run, the script computes its **code key**: a hash
of every file in the tenant except `tenantkit.yaml`, together with the `identity` and `external_accounts` lines of
`tenantkit.yaml` (the only ones a kit script reads when running the tenant's steps). The key is content, not a list
of choices: a future option that changes any file changes the key by itself.

- Always run, for every configuration: `tenantkit new`, `buf lint`, the generated-code freshness check, `gofmt`,
  `tenantkit check`, the manifest contract test, `shellcheck`. These are the steps that read `tenantkit.yaml` or
  the manifest, and they take a few seconds together.
- Run once per code key within a batch: `go vet`, `staticcheck`, `go test -race`, the image build, the smoke test
  and every UI step. A configuration whose key already **passed** in this batch skips them and is reported as
  "same code as #n". A key that failed is not reused: its twin runs in full.
- The UI-only steps (`pnpm check`, the UI image build and `ui-smoke.sh`) are keyed on the `ui/` tree alone and run
  once per distinct `ui/` tree within a batch, with the same passed-only rule.
- Keys live only for the batch. Twins sit one or two indices apart, so nearly all share a batch; one split by a
  batch boundary simply runs in full.
- The summary states, per batch and for the run, how many configurations ran in full and how many were skipped as
  identical, so the reduction is visible and auditable.

To verify while building: that with code generation run (this analysis rendered templates only) twins are still
identical outside `tenantkit.yaml`, and that none of the once-per-key steps reads `tenantkit.yaml` at run time (in
the rendered tenant its name appears there only in comments and messages).

### Failure handling and reporting

- A configuration stops at its first failing step, as a job does today. It does not stop its batch: the script
  records it, continues with the next configuration, and exits non-zero at the end.
- Each configuration runs under a 20-minute timeout; a timeout is a failure of that configuration.
- Each configuration's output goes to its own log file and to the job log inside a collapsed group.
- The job summary gets one table row per configuration: index or file, the choices line, result (passed, failed,
  or same code as #n), seconds. Failing
  rows come first.
- Logs of failed configurations are uploaded as an artifact (7 days). "Re-run failed jobs" re-runs only the batches
  that failed.

### The plan

`tenantkit cross-product plan <batches>` prints a JSON array of `{"first": i, "last": j}` contiguous index ranges
covering `0..count-1` exactly once. Batches are balanced by weight: a configuration with a `ui` part weighs 3, any
other 1 (from 340 s against 110 s). Contiguous ranges keep configurations with the same parts together, which is
what makes the warm caches hit. Unit-tested: full cover, no overlap, order, balance within one configuration's
weight, and refusal of a batch count below 1 or above 256.

`cross-product.yml`:

- `on: workflow_dispatch` only, no inputs. No partial runs exist, so none can go green.
- `prepare` job: builds the codegen image, uploads it as an artifact (`docker save | gzip`, retention 1 day), and
  emits the plan for 40 batches (about 20 minutes each; two waves at 20 in parallel).
- `batch` matrix over the plan, `max-parallel: 20`, `fail-fast: false`, `timeout-minutes: 120`, calling
  `generate.yml` with `first`/`last` and the artifact name.
- `cross-product` verdict job as today: green only if `prepare` and every batch succeeded.
- The two-shard 257–512 arrangement goes away; the plan's 256-batch refusal replaces it.
- Concurrency group `cross-product`, `cancel-in-progress: false`, unchanged.

`generate.yml` inputs: `config` (one testdata path, as today), or `first` + `last` (an index range), and optional
`codegen-artifact` (download and `docker load` before the script). A batch whose artifact has expired (a re-run
more than a day later) fails with a message to dispatch a fresh run; it does not fall back to building the image.

### `ci.yml`

- The 21 covering-set jobs stay one job per configuration, now through the script.
- One new job runs a three-configuration index range that includes a UI configuration, loading the codegen image
  from an artifact built by a small job of its own, so batching, carry-over between configurations and the artifact hand-off run on every pull
  request. (My call.)
- A script test in the `configs` job covers the new `generated-ui-smoke.sh` switches' refusal-first behaviour.

### Release gate

`scripts/release.sh verify` keeps requiring a green `ci.yml` push run for the commit, and for `cross-product.yml`
requires a green run with `event=workflow_dispatch`, `branch=main`, `head_sha=<commit>`. Its failure message names
the remedy: dispatch `cross-product.yml` on `main` and wait for it. `scripts/release-test.sh` asserts the event each
workflow is queried with. A dispatch on another branch can be used to try the workflow and cannot satisfy the gate.

### Documentation

README rows for `release.yml` and `cross-product.yml`, and the comments in `crossproduct.go` / `crossproduct_test.go`
that describe the gate, are updated to: dispatched by hand on `main` before a release, 40 batches, 20 at a time.

## Left to the builder

- The exact shape of the summary table and log grouping.
- Which three indices the pull-request batch job uses.
- Pinned commit SHAs for `actions/upload-artifact` and `actions/download-artifact`.
- Whether the per-batch UI setup lives in the script or a helper it sources.

## Calls made after the builder check (mine)

Index ranges as a script argument; first-failing-step semantics; the leftover-container baseline; no fallback on an
expired artifact; a dedicated image job for the pull-request batch; `upgrade-from` left alone.

To verify while building, not assumed: that base images survive `docker builder prune -af` (otherwise prune only
the build-stage cache by filter), and that one Chromium install per batch matches the Playwright version every
generated tenant resolves.

## As built

- The steps every configuration runs (`buf lint`, freshness, `gofmt`, `tenantkit check`, the manifest test,
  `shellcheck`) run before the once-per-key steps, so the key is known before anything long starts; the commands
  are unchanged.
- The pull-request batch is indices 207–209: a tenant without a UI, one with, and that one's twin under the other
  exposure.
- Base images are pulled into the image store before the first tenant image build, so pruning the build cache after
  each configuration costs no pull.

## Verification

- Pull request: `ci.yml` green, including the new batch job.
- After merge: one dispatched full run on `main`; compare its wall time and per-batch durations with the estimate
  and rebalance the weight or batch count if a batch runs far over 20 minutes. Check the summary's full-run count
  against the 208 distinct code trees.
