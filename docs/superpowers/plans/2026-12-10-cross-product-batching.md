# Cross-product batching Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The 416-configuration release gate runs in about 40 minutes, only when dispatched for a commit to be released, with no configuration dropped.

**Architecture:** One bash script owns the steps a generated tenant must pass and runs many configurations in sequence on warm caches, skipping the expensive steps for code it has already seen pass. `tenantkit cross-product plan` splits the product into weighted contiguous batches; `cross-product.yml` builds the codegen image once and fans the batches out through `generate.yml`.

**Tech Stack:** Go (scaffold, CLI), bash, GitHub Actions, Docker.

**Spec:** `docs/superpowers/specs/2026-12-10-cross-product-batching-design.md`

## Global Constraints

- No file a tenant ships changes (nothing under `go/scaffold/templates/`).
- The tenant's own commands stay as they are (`go test -race ./...`, `go vet ./...`, `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...`, `go tool tenantkit gen|check`).
- Actions are pinned by commit SHA with a version comment, as the existing workflows do.
- 40 batches, `max-parallel: 20`, per-configuration timeout 20 minutes, job timeout 120 minutes, UI weight 3, other weight 1, at most 256 batches.
- `cross-product.yml` takes no inputs.
- A code key that failed is never reused; keys live for one batch.

## Review Focus

- A configuration that fails or times out mid-batch: the batch continues and still exits non-zero (Task 2 test).
- A twin of a configuration that failed: it runs in full, not skipped (Task 2 test).
- A container left running by one configuration: that configuration fails, the next starts clean, the PostgreSQL service is not counted (Task 2 test).
- An expired codegen artifact on a late re-run: the batch fails with a message to dispatch a fresh run (Task 4, workflow step).
- A dispatch on a branch other than `main`: cannot satisfy `release.sh verify` (Task 5 test asserts `branch=main` and `event=workflow_dispatch` in the query).

---

### Task 1: The plan — `tenantkit cross-product plan <batches>`

**Files:** Modify `go/scaffold/crossproduct.go`, `go/scaffold/crossproduct_test.go`, `go/cmd/tenantkit/main.go` (+ its test if one covers `cross-product`).

**Interfaces — Produces:**
- `type Batch struct { First int \`json:"first"\`; Last int \`json:"last"\` }`
- `func CrossProductPlan(docs [][]byte, batches int) ([]Batch, error)` — contiguous ranges covering `0..len(docs)-1` once, in order; fewer ranges than `batches` when there are fewer documents; error when `batches < 1 || batches > 256`. Weight 3 for a document whose `parts` include `ui`, else 1; a range closes when its weight reaches `total/batches` of what remains (greedy on the remaining total, so the last batch is not a leftover).
- CLI: `tenantkit cross-product plan <batches>` prints the JSON array on one line.

- [ ] Tests first: `TestCrossProductPlan` — covers every index once in order; batch weights differ from the mean by at most 3; `plan 1` is one range; `plan 0` and `plan 257` are refused; a plan with more batches than documents has one document per range.
- [ ] Implement, run `go test ./scaffold ./cmd/tenantkit`, commit.

### Task 2: `scripts/generated-tenants.sh`

**Files:** Create `scripts/generated-tenants.sh`, `scripts/generated-tenants-test.sh`.

**Interfaces — Produces:**
- `generated-tenants.sh <work-dir> <tenantkit.yaml>...` and `generated-tenants.sh <work-dir> --indices <first> <last>`.
- Environment: `GENERATED_TENANT_TIMEOUT` (default `20m`); `GITHUB_STEP_SUMMARY` (summary table appended when set); `GENERATED_TENANTS_HOOKS` (test seam: a file sourced after the step functions are defined, to replace them).
- Step functions, each run with the tenant directory as `$1`: `steps_always`, `steps_code`, `steps_ui_only`, `steps_ui`; `batch_setup`, `ui_setup` (once, lazily).
- Internal re-exec `generated-tenants.sh --one <state-dir> <label> <config> <tenant-dir>` so `timeout` can bound one configuration.
- State under `<work-dir>/state`: `passed/<code-key>` and `ui-passed/<ui-key>` hold the label that passed; `logs/<label>.log`; `results.tsv` (`label<TAB>choices<TAB>result<TAB>seconds`), result one of `passed`, `failed`, `same code as <label>`.
- Exit 0 only when no row is `failed`.

Behaviour, from the spec's "One script owns the steps", "Isolation inside a batch", "Identical code runs once", "Failure handling and reporting". The code key is `sha256` over the sorted `sha256sum` list of every file under the tenant except `tenantkit.yaml` and `.git/`, plus the `identity:` and `external_accounts:` lines of `tenantkit.yaml`; the UI key is the same over `ui/` alone.

- [ ] Tests first (`generated-tenants-test.sh`, hooks replace the step functions, a fake `docker` on `PATH`): all pass → exit 0 and one row each; a failing configuration → later ones still run, exit 1, its row `failed`; two configurations with identical trees → second is `same code as`, `steps_code` ran once, `steps_always` twice; identical trees where the first failed → second runs in full; a configuration exceeding the timeout → `failed`, the next runs; a container listed after a configuration that was not there before → `failed` and `docker rm -f` called for it; summary file has the header and failing rows first.
- [ ] Implement, run the test, commit.

### Task 3: `generated-ui-smoke.sh` — packs, browsers, all role sets

**Files:** Modify `scripts/generated-ui-smoke.sh`, `scripts/generated-ui-smoke-test.sh`.

- `KIT_UI_PACKS=<dir>`: copy the `.tgz` files from there instead of install/build/pack of the kit UI.
- `KIT_UI_BROWSERS_READY=1`: skip `playwright install`.
- `--all-role-sets`: tenant install and `pnpm check` once, then for `""`, `--renamed-admin`, `--renamed-member`, `--without-member`, `--legacy-roles` the role edit, end-to-end run, skipped-test comparison and visual pass, each restoring `roles.yaml`. Refactor the per-mode body into a function; single-mode flags keep working.
- [ ] Test first: the refusal cases also hold with `--all-role-sets` and with both switches set. Implement, run, commit.

### Task 4: Workflows

**Files:** Modify `.github/workflows/generate.yml`, `cross-product.yml`, `ci.yml`.

- `generate.yml` inputs: `config`, `first`, `last`, `codegen-artifact` (all strings, default `""`). Steps: checkout, setup-go, setup-node, corepack, optional artifact download + `zstd -d | docker load` (a missing artifact fails with "the codegen image artifact has expired; dispatch cross-product.yml again"), run the script, upload `state/logs` of failed configurations on failure (7 days). `timeout-minutes: 120`. PostgreSQL service unchanged.
- `cross-product.yml`: `on: workflow_dispatch`; `prepare` (build image, `docker save | zstd`, upload retention 1 day, `plan 40` to an output); `batch` matrix `max-parallel: 20`, `fail-fast: false`; verdict job `cross-product` over `needs.*.result`.
- `ci.yml`: `generate` unchanged in shape; new `batch-image` + `generate-batch` jobs running one three-index range that includes a UI configuration via the artifact; `configs` job also runs `scripts/generated-tenants-test.sh`.
- [ ] Validate YAML parses; commit.

### Task 5: Release gate

**Files:** Modify `scripts/release.sh`, `scripts/release-test.sh`.

- `verify`: `ci` queried with `event=push`, `cross-product` with `event=workflow_dispatch`, both `branch=main&head_sha=<sha>&status=success`. Failure text for cross-product: `no successful cross-product run on main for <sha>: dispatch cross-product.yml on main and wait for it`.
- [ ] Test first: the recorded `gh` calls carry those events; the missing-run message names the dispatch. Implement, run, commit.

### Task 6: Documentation and verification

- README rows for `release.yml`, `cross-product.yml`, `generated-ui-smoke.sh`, new row for `generated-tenants.sh`; comments in `crossproduct.go`/`crossproduct_test.go`; usage line in `main.go`.
- [ ] `go test ./...` in `go/` for touched packages, all script tests, push, watch `ci.yml` on the pull request; verify the two build-time claims in the spec from the first CI logs.
