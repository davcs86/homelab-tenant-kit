# The reference tenant

The kit's own visual baselines (spec §6.6, G12). `scripts/reference-tenant.sh` generates
`testdata/configs/api-ui-local-sso.yaml` (`[api, ui]`, `identity: [local, sso]`, SQLite: every kit screen and both
identity sections) with this checkout's kit, into a temporary directory outside git. It lays `overlay/` over it,
runs `tenantkit check` and `pnpm check`, and starts the API and the UI as the tenant's `scripts/ui-e2e.sh` does. It
then captures every state below in six variants and compares each with `baselines/<project>/<page>/<NN-state>.png`
at **zero differing pixels**, every pixel compared exactly (`threshold: 0`). axe runs on every captured state and
must find nothing.

The browser is the Chromium of `mcr.microsoft.com/playwright:v1.65.1-noble`, pinned by its linux/amd64 digest in the
script and reached through `npx -y playwright@1.65.1 run-server` (`connectOptions` with `exposeNetwork: '<loopback>'`).
The browser, its fonts and its rasteriser are the same on every machine and in CI. The product font (Geist) is
served by the app from fontsource, as in any tenant. A machine that is not amd64 runs the same image under emulation.

## Run it

Needs Go, Node and pnpm, Docker, and the plugins `tenantkit new` generates with (`TENANTKIT_CODEGEN=local` with
`buf`, `protoc-gen-go`, `protoc-gen-connect-go` and `protoc-gen-es` on `PATH`, as the `reference` job installs
them), or the codegen image.

```sh
scripts/reference-tenant.sh                 # compare; a difference names each baseline that differs
scripts/reference-tenant.sh --pages users   # one page, or several: --pages login,users
scripts/reference-tenant-test.sh            # the self-test (the reference job)
scripts/reference-tenant-test.sh --quick    # its argument refusals only (the configs job)
```

| Option | Meaning |
|---|---|
| `--update` | Writes the baselines of the selected pages afresh instead of comparing. Run by hand, never by CI (it refuses when `CI` is set). Look at every image it writes before committing it. |
| `--palette <css>` | Replaces the copy's palette block (`ui/src/routes/layout.css` after its `@import` lines) with `<css>`. |
| `--baselines <dir>` | Compares with (or writes) `<dir>/<project>/<page>/<NN-state>.png` instead of `baselines/`. |
| `--tolerance <ratio>` | Lets that share of each image's pixels differ (`maxDiffPixelRatio`); 0 by default. Each pixel is still compared exactly, except in a palette proof (below). Not for the kit's own baselines. |
| `--pages <list>` | Only these pages: the names of `e2e/<page>.visual.spec.ts`. |

`--palette` together with `--baselines` is a palette proof, described in its own section below. `--palette` alone,
as the self-test uses it, is an ordinary comparison with the kit's baselines, every pixel compared exactly. With
`--palette`, the tenant's own `e2e/palette.spec.ts` also runs on the palette.

`REFERENCE_WORK=<dir>` builds the copy in `<dir>` and keeps it. The next run with the same `<dir>` reuses the copy
and rebuilds only the UI. On a failure the actual and diff images are in `<dir>/run/results`. The CI job uploads
them as an artefact.

## The files

- `overlay/`: **tenant-owned pages only**, laid over the generated tenant. The script refuses a path the copy's
  `tenantkit.sum` lists as kit-owned, `tenantkit.yaml` or `tenantkit.sum`, a path under any of them (a kit-owned link
  such as `.claude/skills`), and any link; `reference-tenant-test.sh` checks the refusals.
  - `ui/src/routes/(app)/reference/gallery`: every kit component in each of its states, one section (or group of small
    sections) per `?section=`.
  - `ui/src/routes/(app)/reference/records`: a record list whose Add item and Edit open FormSheets over their own pages
    (`new`, `[id]/edit`), in memory only, with a `control` endpoint that the specs use to empty it, seed it or fail
    the next save. The shell's `DrawerHost` opens only the kit's own pages in its sheet, so the list opens its own
    sheet in `page.state.record`.
  - `ui/src/routes/(app)/reference/form`: a wide two-column form (DESIGN §2.1).
  - `ui/src/routes/(app)/reference/long`: a page longer than the screen, for the 200 % text check.
  - `ui/src/routes/reference/set-password` and `reference/sign-in`: outside the shell, signed in. The second renders
    `LoginScreen` from props, since `/login` is kit-owned.
- `e2e/*.visual.spec.ts`: one spec per page, with `e2e/reference.ts`, their helpers (`capture`, `signIn`, the masks).
  `playwright.reference.config.ts` holds the six projects. Both are copied into the generated copy's `ui/`, never
  into a tenant.
- `e2e/proof.spec.ts` and `playwright.palette.config.ts`: the palette proof's capture and the run of the tenant's
  `palette.spec.ts` (below). They are copied into the copy's `ui/` in the same way.
- `palettes/warm/`: the palette proof's fixture: `palette.css`, `SOURCE`, and `baselines/` with its `app-name`.
- `baselines/<project>/<page>/<NN-state>.png`: kit-owned, in git without LFS. Their total is held to 10,000,000 bytes
  (OQ-4). The script prints the total and fails above it.

## What makes a capture the same on every run

- One browser build everywhere (above), launched with `--disable-partial-raster` and `--disable-skia-runtime-opts`.
  The first matters because a repaint of only a changed part rasterises that part's edges a level differently from
  a whole repaint. Without it, a state reached by an in-page update (`login/02-refused`) differed by 1 to 8 pixels
  depending on what the page did before. The second keeps Skia to its portable code paths, not the ones it picks for
  the CPU it runs on. run-server accepts Chromium arguments only with `--unsafe`, and the script publishes its port
  on loopback only.
- `deviceScaleFactor: 1`, `locale: 'en-US'`, `timezoneId: 'UTC'`,
  `reducedMotion: 'reduce'`; `animations: 'disabled'` and `caret: 'hide'`.
- Before each capture: `document.fonts.ready`, the mouse at 0,0, and the window scrolled to the top. A whole-page
  capture grows the viewport to the page's height first, so that fixed parts (the phone's tab bar, a sheet, the side
  navigation) sit where they would on a screen that tall, not over the page's middle. The viewport is restored after.
- The browser's clock is fixed at 2026-12-01T12:00:00Z (`page.clock.setFixedTime`).
- Fixed usernames: `ref-admin` (the only administrator) and `ref-member` (the role without user administration), each
  with a random password that no capture shows. Passwords a capture does show as dots (`users/03-refused`) are
  fixed strings, so their length is fixed. The refused sign-in uses `ref-nobody`, which holds no account.
- Every state starts from a known state. `tokens` revokes ref-admin's tokens first and last. `records` empties and
  seeds the list with fixed values. `account` changes the password back after `02-saved`. No other state changes
  anything.

### Masks and substitutions

These are the only ones. Every other pixel of every state is compared.

| States | What | Why |
|---|---|---|
| `tokens/03-created` | The `New token` field is masked (drawn as a magenta box) | It holds the token just created, a random secret, different at every run. Its box has a fixed size. |
| `tokens/01-list`, `02-new-token-sheet`, `03-created`, `04-revoke-confirm` | Each `<time>` is rewritten to the date it would show were the server's "now" the fixed clock, as many days ahead as it is (`serverDatesAtFixedNow`) | The API sets a token's expiry from its own clock, which the browser's fixed clock does not reach. The date's width changes the table's columns, so a mask would not keep them in place. |

## State inventory

Six projects, the design system's verification variants (DESIGN §12): `phone-light` and `phone-dark` at 390 × 844,
`desktop-light` and `desktop-dark` at 980 × 780 (the side navigation), and `light` and `dark` at 1280 × 800 (the
wide layout), the last two named as the generated `playwright.visual.config.ts` names them. Each theme follows the
device (`colorScheme`); no theme cookie is set.

| Page | Where | Owner | States | Projects |
|---|---|---|---|---|
| `login` | `/login`, signed out | kit | `01-default`, `02-refused` (wrong password, username kept) | 6 |
| `home` | `/` | the generated, tenant-owned page in the kit shell | `01-default` | 6 |
| `account` | `/account` | kit | `01-default`, `02-saved` (password changed), `03-sso-linked` (`/account?sso=linked`, where the callback lands after a link) | 6 |
| `tokens` | `/account/tokens` | kit | `01-list`, `02-new-token-sheet`, `03-created`, `04-revoke-confirm` | 6 |
| `users` | `/admin/users` | kit | `01-list`, `02-add-user-sheet`, `03-refused` (a username that is taken), `04-roles-sheet`, `05-lock-out` (disabling the last administrator) | 6 |
| `roles` | `/admin/roles` | kit | `01-default` | 6 |
| `theme` | the Change theme sheet over `/` | kit | `01-sheet` | 6 |
| `more` | the More sheet over `/` | kit | `01-sheet` | 2 (phone only) |
| `gallery` | `/reference/gallery?section=…` | overlay | `01-buttons`, `02-badges-and-alerts`, `03-cards`, `04-fields` (one focused), `05-choices`, `06-disclosure-and-progress`, `07-table-and-headers`, `08-error-summary`, `09-dialog`, `10-toast` (with Undo), `11-failure-toast` | 6 |
| `records` | `/reference/records` | overlay | `01-empty`, `02-filled`, `03-add-sheet`, `04-edit-sheet`, `05-failed-save` (the sheet keeps every value) | 6 |
| `form` | `/reference/form` | overlay | `01-default`, `02-refused` (error summary and field errors) | 6 |
| `long` | `/reference/long` | overlay | `01-default`, `02-text-200` (200 % text, the viewport only; no sideways scroll is asserted over the whole page) | 6 |
| `set-password` | `/reference/set-password` | overlay | `01-default`, `02-refused` (too short) | 6 |
| `sign-in` | `/reference/sign-in` | overlay (`LoginScreen` from props, password only) | `01-default` | 6 |

That is 40 states in every project and 41 at phone width: 242 PNGs. The gallery's alert dialog and sheet are not
captured on their own, because `tokens/04-revoke-confirm` (an AlertDialog) and `theme/01-sheet`,
`users/02-add-user-sheet` and `records/03-add-sheet` (Sheets) show them.

## The palette proof

Spec §6.6 and decision 11 say that the kit UI differs from the design system it was built from only in the palette.
The proof renders the kit's components with another product's palette and compares them with that product's own
baselines, as that product compares them (OQ-5, confirmed by the owner):

```sh
scripts/reference-tenant.sh --palette testdata/reference/palettes/warm/palette.css \
  --baselines testdata/reference/palettes/warm/baselines --tolerance 0.08 --pages sign-in,set-password
```

The `reference` CI job runs it after the self-test, on the copy the self-test built. It always uploads
`reference-palette-proof-results`, which holds the actual, expected and diff images of every capture that differs
by at least one pixel.

- **The fixture.** `palettes/warm/` holds happybabytracker's palette, and its baselines of the two pages its own
  suite compares that kit components render: `sign-in` and `set-password`, in all six variants, 12 PNGs. `SOURCE`
  names the repository, the commit and every path. Its error page is left to that product's port (Phase 6), since
  the kit has none. `palette.css` maps the source's colour values onto `PALETTE_TOKENS` token for token. The source
  has no `--destructive-foreground`, so the kit's value stays. `baselines/app-name` holds the app name the
  baselines show.
- **What renders.** `e2e/proof.spec.ts` renders the reference's own `reference/sign-in` (`LoginScreen` from props,
  password only) and `reference/set-password` pages, signed in, with `?app=<app-name>`. Each page renders once per
  baseline. The viewport is that baseline's frame, read from its PNG header (width at byte 16, height at byte 20) as
  the product's `ui/tests/visual/pages.visual.spec.ts` reads it. The capture is that viewport. axe runs on every
  capture and must find nothing.
- **How it compares.** These are the product's own semantics, not the kit's. Each capture is compared with
  `maxDiffPixelRatio: <--tolerance>`, and the per-pixel `threshold` is left at Playwright's default (0.2), as
  happybabytracker `eed1177` compares these pages: `ui/tests/visual/matched.ts:3-7` sets 0.08, and
  `ui/tests/visual/pages.visual.spec.ts:41` passes `maxDiffPixelRatio: tolerance` and sets no `threshold`. The owner
  chose on 2026-12-10 to match that product's tolerance exactly. This applies only to a palette proof
  (`--palette` with `--baselines`, which then requires `--tolerance` and refuses `--update`). The kit's own
  comparison is unchanged: all 242 states at `threshold: 0` with zero differing pixels
  (`playwright.reference.config.ts`).
- **What it reports.** For each baseline, the script prints its frame, the number and share of pixels that differ at
  that threshold (measured by the same comparison with no pixel allowed, which decides nothing), and whether the
  share is `within` the tolerance or `BEYOND` it.
- **The palette's own checks.** With any `--palette`, the tenant's kit-owned `e2e/palette.spec.ts` runs on the
  palette (`playwright.palette.config.ts`), at 390, 980 and 1280 px, in both themes at each width. Every fixed token
  must keep the kit's value, and every pair of `CONTRAST_PAIRS` must be at WCAG AA.
- **A page beyond the tolerance** is listed for the owner (owner gate 3), with its page, variant, ratio and diff
  image. It is never tolerated up. The tolerance is not raised, no baseline is changed, and nothing is masked to
  hide it.

### Listed for the owner (owner gate 3)

These are the results when the proof was added, in the pinned browser. The proof fails on each one until the owner
decides.

| Page | Variant | Frame | Differing pixels (threshold 0.2) | Share | Tolerance |
|---|---|---|---|---|---|
| `set-password` | `phone-light` | 390 × 800 | 37,112 | 0.1189 | beyond 0.08 |
| `set-password` | `phone-dark` | 390 × 800 | 37,352 | 0.1197 | beyond 0.08 |

The other ten are within 0.08:

- `sign-in`: 0.0308 and 0.0309 at 390 px, 0.0141 at 980, and 0.0105 at 1280.
- `set-password`: 0.0567 and 0.0569 at 980, and 0.0424 and 0.0426 at 1280.

axe finds nothing on any of the 12 captures.

The set-password difference is one of layout, not palette. The product's page puts the app name and the heading
("Set your password") above the card, and shows a filled Username field and "At least 12 characters". The
reference's page puts the heading inside the card and shows the kit's 16-character minimum without a username.
At 390 px this moves the Set password button 62 px, and the button's two fills alone account for most of the
differing pixels.

The tenant's `palette.spec.ts` names one pair under its minimum with this palette, at every width:

- `--input` on `--background` is 1.28:1 in light and 1.70:1 in dark, under 3:1.

The source gives `--input` the value of its `--border`, and `BRAND.md`'s contrast table does not list this pair.
Every other pair passes, every fixed token keeps the kit's value, and `auto` on a dark device resolves to the dark
palette with and without JavaScript.

## Updating the baselines

A change that alters what a kit page looks like fails the comparison and names each baseline that differs. If
the change is intended:

1. Run `scripts/reference-tenant.sh --update` (or `--update --pages <page>` for the pages it touches).
2. Look at every image it rewrote: `git diff --stat testdata/reference/baselines`, then each image. Check that
   each shows the state its name says, and not an error page or a blank one.
3. Commit the images with the change, and say in the pull request what changed and the new total size.

Never raise a tolerance, and never add a mask without a row in the table above.
