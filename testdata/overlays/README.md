# Covering-configuration overlays

`scripts/generated-tenants.sh` lays `overlays/<name>/` over the tenant it generates from `configs/<name>.yaml`, right
after `tenantkit new` and before the tenant's own steps (freshness, `tenantkit check`, Go tests, the image, the UI's
`pnpm check` and end-to-end tests). An overlay holds **tenant-owned files only**: the script refuses a path the
tenant's `tenantkit.sum` lists as kit-owned, `tenantkit.yaml` and `tenantkit.sum`. It lets a covering configuration
exercise what the kit lets a tenant replace, which the kit's own defaults cannot show.

- `api-ui-local-sso-v14/`: kit v1.4's UI slots (spec 2026-12-09 G23, Phase 6 Task A8). Its `ui/src/lib/slots/`
  replaces the three defaults: a layout that adds a line naming the user it is handed, an account section whose load
  asks the API who the session's person is, and a handle that answers `/tenant-handle` itself.
  `ui/e2e/slots.spec.ts` checks each. The configuration's `ui.public_paths` are checked by the kit's own
  `auth.spec.ts`. It also holds a tenant page for kit v1.4's tenant SSO purpose (spec 2026-12-09 G26, Phase 6 Task
  A7): `ui/src/routes/invite/[token]/sso/` starts `{ tenant: 'invite' }` and shows the claims it opens, and
  `ui/e2e/sso-purpose.spec.ts` checks the round trip on the stub provider, single use and a refusal's way back, and
  (kit v1.4.2) that a provider sign-in more than 30 s older than the flow is refused (the stub's `authTimeAgo`). For
  kit v1.4.2's `ui.e2e_role` (Phase 6 Task B9) its `api/acl/roles.yaml` adds `reader`, the configuration's
  `ui.e2e_role`, and its handle answers 404 at `/` to a person holding `member`, the first role without user
  administration, as happybabytracker confines its admin: the kit's own specs that sign in a role's group
  (`sso.spec.ts`) pass only because the tests give their people `reader`. Its `ui/src/service-worker/` is a service
  worker typed as a worker by its own `tsconfig.json` (`ExtendableEvent`), which `pnpm check` passes only while the
  kit's `ui/tsconfig.json` leaves the directory out (kit v1.4.2).
- `api-local-grants/`: a role set in which no role holds `tenantkit_users:read` or `tenantkit_users:manage` (kit
  v1.4.1, Phase 6 Task B4): valid, with `tenantkit check`'s notice, as happybabytracker's is. Its `api/acl/roles.yaml`
  keeps `admin` and `member` without user administration and adds a grant-only `caregiver`. The generated
  `TestSignInGivesASessionForTheAPI` still signs in and calls `WhoAmI`, and skips its `ListUsers` subtest; the smoke
  test makes its first person with `admin`, the first role listed.
- `api-ui-local-offline/`: `NavEntry`'s `permission` (UX audit, KIT-25). Its `ui/src/lib/nav.ts` adds two entries to
  the offline sample's, whose Home has an icon of the kit's (KIT-05): `Stock`, for a person who holds `item:read`, and `Vault`, whose permission no role has.
  `Items` and `Add item` stand in a group and `Vault` in one of its own (kit v1.8.0), so the kit's `shell.spec.ts` reads a
  navigation with groups, and the name of a group nobody has an entry of is not drawn.
  `ui/e2e/nav-permission.spec.ts` checks which of them a person with a role and one without see, in the layout of
  `(app)` and in that of `(offline)`, and that the entries of `nav.ts` stand before the kit's. It also checks the two error pages a new tenant gets (KIT-03), which are the
  tenant's own, so the kit's specs do not read them: `ui/e2e/error-page.spec.ts` for `+error.svelte`, and
  `ui/e2e/errors/api-down.spec.ts` for `error.html`, in the project that runs with the API stopped. Their titles, and the
  first link of the navigation, read the configuration's `ui.product_name` (kit v1.8.0). Its `collections.ts` exports
  `unsent` (kit v1.8.0), which the generated sample has no use for: `/drafts` writes a row that no outbox entry stands
  for, and `ui/e2e/unsent.spec.ts` reads the status, the sync sheet and the question before signing out.
- `api-ui-local-sso-v13/`: kit v1.4.2's account-section API (owner decision 2026-12-16). Its `ui/src/lib/slots/account.ts`
  takes `AccountSection` from the kit's `lib/account-sections.ts`: `nickname` has an action of its own, with a refusal,
  and `with-role` is shown only to a person holding a role, in the left column (`column: 'main'`, UX audit KIT-06).
  `ui/e2e/account-sections.spec.ts` checks the columns, that a section's
  answer reaches that section only, never the password card, and that the hidden section is not drawn and its action
  answers 404; the kit's `account.spec.ts` and `nojs.spec.ts` then change the password through `?/password`.
  Its `ui/src/lib/nav.ts` has three primary entries, a full tab bar (UX audit 2026-12-24): the kit's `targets.spec.ts`
  then measures the names of four tabs at 320 and 360 px and 200 % text, which the kit's own one tab cannot show.
  `api-ui-local-sso-v14/`'s `account.ts` keeps its own pre-v1.4.2 section type, so the same release runs a section that
  does not know the new fields, unchanged.
