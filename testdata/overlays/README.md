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
  `auth.spec.ts`.
