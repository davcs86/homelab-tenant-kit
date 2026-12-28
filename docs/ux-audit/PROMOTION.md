# What moves into the tenant kit

This report turns the audits of the kit and its tenants into changes to the kit. A change is here because its cause
is in `@hom3lab/tenant-kit-ui`, in `@hom3lab/tenant-kit-server`, in a generated file or in the design system, so that
fixing it in one tenant would leave it in the others. Each change lists the findings it closes and the tenants that show
them.

printqueue is not built on the kit and takes nothing from it; its findings are its own.

Design documents: most changes also change a rule of the design system. Rule 6 of `ui/design-system/AGENTS.md` says that
those documents change only when an owner decides a change. The owner decided on 2026-12-23: yes to the rules below, and
a release as v1.7.0. They are listed at the end, old and new side by side. Of what is marked as an owner decision
only DESIGN 2.1 changes, by a new decision of the owner (the third table). In the documents a changed rule is marked `_(UX audit, 2026-12-23)_`.

Versions: the design system goes from 1.0 to 2.0, because its README makes a changed or removed rule a major. The kit
goes to v1.7.0: no export is removed, and an unchanged tenant must still build, which the kit's upgrade test proves.
These exports behave differently, though, and a tenant has to know it. The release notes list them beside the renamed
buttons and links:

- `toHttpError` answers 504 and no longer 503 when the API ran out of time. A tenant that tests for 503 adds 504.
- `savedAs` sends a form once, shows its toast after a redirect too, and no longer takes a redirect to `/login` for a
  save. A submit of the tenant's own around it goes into `once`.
- `failedSave` on a page in `FormFrame` shows an alert above the form and no longer a toast.
- `FormErrorSummary` moves the focus to the first field that its errors name, and takes it itself only when none does.
- `Dialog.Footer` and `AlertDialog.Footer` show their buttons in the order of the source, so the action has to come
  first there.
- `Toggle` draws its own check. A tenant that draws one in it removes that one.

## The changes

| | Change | Kind | Worst finding | Findings | Tenants that show it |
|---|---|---|---|---|---|
| [K1](#k1) | Lists are rows in a card | screens, component | critical | 6 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K8](#k8) | Every outcome is told | pattern, screens | critical | 7 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K13](#k13) | Offline screens that explain themselves | component, generated files | critical | 10 | trackstand |
| [K2](#k2) | Error pages | component, starter files | major | 1 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K3](#k3) | Navigation that says where you are | component, generated layout | major | 5 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K4](#k4) | One page layout | component, screens | major | 4 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K5](#k5) | Form parts | components, generated pages | major | 11 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K7](#k7) | Dialogs and sheets | components | major | 6 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K9](#k9) | Empty and first screens | component, starter files | major | 3 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K14](#k14) | A form is sent once | pattern, skill | major | 1 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K15](#k15) | The shell steps back when asked | component | major | 2 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K6](#k6) | One wording for one event | sentences, generated pages | minor | 4 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K10](#k10) | Account knows the account | contract, screen | minor | 2 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K11](#k11) | Sync sheet | pattern | minor | 2 | trackstand |
| [K16](#k16) | Signed-in devices | component, generated file | minor | 1 | commsgun, glpbuddy, happybabytracker, trackstand |
| [K12](#k12) | Pressed and disabled controls | components | polish | 1 | the reference tenant only |

## The order

What depends on what. A step needs the ones above it; changes in one step can be built side by side.

1. K4 `Page`, K5 form parts, K6 the sentences, K9 `EmptyState`.
2. K2 `ErrorScreen` (K13 uses it), K7 dialogs and sheets, K12.
3. K1 rows, K3 navigation, K10, K15.
4. K14 `once`, then K8 (it needs K6's sentences, the row message of KIT-33 and the summary of KIT-50).
5. K16 (needs `Page` and K8's outcomes), K13, K11.

`patterns/drawer.ts` is changed by KIT-65 (K7), KIT-61 (K14) and KIT-34, 38, 66 and 67 (K8): one person builds those, in
this order.

Every tenant, after the upgrade: regenerate its visual baselines and look at each changed picture; update its own
end-to-end specs for renamed buttons and links ("New token", "Create user", "Sign in with SSO") and for the new
sentences.

### K1

**Lists are rows in a card** · screens, component

Users, Access tokens, Roles and the sample record list stop being tables. `Collapsible` gets a row form; a user is a row that opens to its actions, an access token a row with Revoke, a role a row that opens to its permissions. A refused Disable is said in the row it is about.

**Design documents:** COMPONENTS 5 (row form, `RowList`) and 17 (Roles). Rows for Users and Access tokens are what COMPONENTS 15 asks for today.

**After the upgrade a tenant:** gets the new screens without a change. End-to-end specs that open a user's action first open the row.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-01](README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are | critical | fixed | commsgun [CG-31](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-31); glpbuddy [GB-49](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-49); trackstand [TS-45](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-45) |
| [KIT-02](README.md#kit-02) On a phone the Revoke button of an access token is off screen | critical | fixed | - |
| [KIT-33](README.md#kit-33) A refused Disable is silent when the list is scrolled | critical | fixed | commsgun [CG-41](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-41); glpbuddy [GB-50](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-50); happybabytracker [HB-02](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-02), [HB-03](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-03); trackstand [TS-44](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-44) |
| [KIT-17](README.md#kit-17) A user with no role shows an empty cell | minor | fixed | commsgun [CG-56](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-56); glpbuddy [GB-80](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-80); trackstand [TS-84](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-84) |
| [KIT-19](README.md#kit-19) Roles nests cards inside a table, and the names do not line up | minor | fixed | commsgun [CG-57](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-57); glpbuddy [GB-66](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-66); trackstand [TS-85](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-85) |
| [KIT-26](README.md#kit-26) The sample record list is a table of things to act on | minor | fixed | - |

### K8

**Every outcome is told** · pattern, screens

A save on a page is told as in a sheet, a failed one above its form; Revoke and Change password raise a toast; toasts share one height and one style; a lost connection does not clear a password. A failed save stays in view in a long sheet, and Save stays under the finger. One function, `saveFailure`, tells what an answer means: signed out (nothing was saved, and the next Save checks that the same person is back), no answer (it may be saved), offline, or a failing server. After a lost answer, `loadAgain` loads what a stored save would have loaded, and never replaces a typed value.

**Design documents:** DESIGN 4.3 and 8.1; 8.2 gets three sentences, for an ended session, for somebody else signed in and for no answer; 8.3 and PATTERNS P6 name 504 beside 503; PATTERNS P1 (the alert that stays in view, a sheet that cannot open) and P3 (which failures are a toast).

**After the upgrade a tenant:** with a helper or a submit of its own calls `saveFailure` in it, or the fault stays: happybabytracker, glpbuddy, commsgun's probe (CG-40, CG-76, CG-77) and trackstand's forms (TS-12). An action that refreshes its page calls `loadAgain`. One that maps the API's codes itself gives the time limit its own answer: happybabytracker in `hbt-api.ts`, `outcome.ts` and its `+error.svelte`, commsgun in `probe.ts`. One whose `slots/handle.ts` sends people away by path lets `/api/session` through (happybabytracker, for the admin).

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-66](README.md#kit-66) After the session has ended, a save that was lost is announced as saved | critical | fixed | commsgun [CG-76](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-76); glpbuddy [GB-69](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-69); happybabytracker [HB-84](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-84); trackstand [TS-102](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-102) |
| [KIT-64](README.md#kit-64) A failed save in a long sheet is told out of sight | major | fixed | commsgun [CG-75](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-75); glpbuddy [GB-71](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-71); happybabytracker [HB-82](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-82); trackstand [TS-77](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-77) |
| [KIT-67](README.md#kit-67) A save whose answer was lost is told as not saved | major | fixed | commsgun [CG-77](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-77); glpbuddy [GB-01](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-01); happybabytracker [HB-85](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-85), [HB-86](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-86); trackstand [TS-103](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-103) |
| [KIT-34](README.md#kit-34) Several outcomes are not told, or not like the rest | minor | fixed | commsgun [CG-62](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-62); happybabytracker [HB-27](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-27); trackstand [TS-92](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-92) |
| [KIT-38](README.md#kit-38) A failed save on a page is told in a toast that leaves | minor | fixed | commsgun [CG-45](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-45); glpbuddy [GB-86](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-86); happybabytracker [HB-04](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-04), [HB-28](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-28), [HB-76](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-76); trackstand [TS-64](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-64) |
| [KIT-49](README.md#kit-49) Sign in clears the password when the connection was the problem | minor | fixed | commsgun [CG-69](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-69); glpbuddy [GB-57](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-57); happybabytracker [HB-77](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-77); trackstand [TS-60](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-60) |
| [KIT-40](README.md#kit-40) Toasts end with and without a full stop, and differ in height | polish | fixed | commsgun [CG-47](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-47); glpbuddy [GB-67](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-67); happybabytracker [HB-56](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-56); trackstand [TS-66](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-66) |

### K13

**Offline screens that explain themselves** · component, generated files

A question stands above the sheet that asked it. A storage failure is told once, with its real cause. The sync status is quiet while it says Synced, keeps its place, and opens the sheet over the page. The offline pages use `ErrorScreen`. An update waits while a screen says that something is running. The status counts the rows of the sheet, not the parts they are sent in. The app on the home screen can start at an offline screen.

**Design documents:** DESIGN 2 (the layers) and 8.7 (a third title), COMPONENTS 19 (the quiet status, what N counts, `onopen`, where the deferSignIn sentence goes), PATTERNS P15 (the storage sentences, the group row, Discard, an update that waits).

**After the upgrade a tenant:** with `ui.offline` get it on upgrade. To open the sheet in place, their Layout slot passes the new value to `SyncStatus`; a screen that cannot save says "Couldn't save." beside its form and never a cause, which the shell gives. A tenant with offline screens calls `hold()` around a running activity and exports `startUrl`; without them nothing changes.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-51](README.md#kit-51) A question asked from the More sheet opens behind it | critical | fixed | trackstand [TS-43](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-43) |
| [KIT-52](README.md#kit-52) A failure of the device's storage is explained by a cause that is not true | major | fixed | trackstand [TS-47](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-47) |
| [KIT-57](README.md#kit-57) Update ready reloads the page in the middle of something | major | fixed | trackstand [TS-67](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-67), [TS-75](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-75) |
| [KIT-68](README.md#kit-68) Update ready can do nothing at all on a busy device | major | fixed | - |
| [KIT-53](README.md#kit-53) The sync status touches the page's own button | minor | fixed | trackstand [TS-52](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-52) |
| [KIT-54](README.md#kit-54) The sync status leaves the page to open a sheet over nothing | minor | fixed | trackstand [TS-53](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-53) |
| [KIT-55](README.md#kit-55) "Sign in to sync" moves the page down in the middle of something | minor | fixed | trackstand [TS-56](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-56) |
| [KIT-56](README.md#kit-56) The offline pages are bare | minor | fixed | trackstand [TS-57](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-57) |
| [KIT-59](README.md#kit-59) The sync status counts parts, not things | minor | fixed | trackstand [TS-54](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-54) |
| [KIT-60](README.md#kit-60) An installed app opened without a connection starts one tap away from its offline screen | minor | fixed | trackstand [TS-98](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-98) |

### K2

**Error pages** · component, starter files

`ErrorScreen` in the package; `+error.svelte` and `error.html` as starter files that belong to the tenant.

**Design documents:** DESIGN 3.4 and 8.3 (the pages exist now); COMPONENTS gets `ErrorScreen`.

**After the upgrade a tenant:** gets both files on upgrade, unless it has its own, which stay.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-03](README.md#kit-03) Three bare pages stand in for the error pages | major | fixed | commsgun [CG-32](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-32); glpbuddy [GB-51](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-51); happybabytracker [HB-57](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-57); trackstand [TS-46](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-46), [TS-71](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-71), [TS-74](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-74) |

### K3

**Navigation that says where you are** · component, generated layout

The current entry is marked in the side navigation, in More and in the tabs; every entry has an icon or a dot; the app's entries come before the kit's; `nav.ts` can give an icon and mark an entry primary.

**Design documents:** DESIGN 3.1 (order), COMPONENTS 10 (the mark, the dot of an entry without an icon).

**After the upgrade a tenant:** can type `nav.ts` as `NavEntry[]`, give icons, mark a primary entry and name the permission an entry needs. commsgun, glpbuddy and trackstand add `@lucide/svelte` at the kit's version for icons of their own. `nav.ts` and the home page are the tenant's files: what KIT-24 changes in them for a new tenant, each existing one does itself (GB-65, HB-42, TS-07).

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-04](README.md#kit-04) The current page is not marked in the navigation | major | fixed | commsgun [CG-33](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-33); glpbuddy [GB-52](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-52); happybabytracker [HB-70](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-70); trackstand [TS-48](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-48) |
| [KIT-05](README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes | major | fixed | commsgun [CG-10](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-10), [CG-34](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-34); glpbuddy [GB-11](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-11), [GB-53](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-53); happybabytracker [HB-44](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-44); trackstand [TS-38](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-38) |
| [KIT-24](README.md#kit-24) A phone tab bar with one tab | minor | fixed | glpbuddy [GB-65](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-65); happybabytracker [HB-42](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-42); trackstand [TS-07](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-07) |
| [KIT-25](README.md#kit-25) A tenant's own secondary pages come after user administration | minor | fixed | commsgun [CG-60](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-60); glpbuddy [GB-11](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-11); trackstand [TS-89](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-89) |
| [KIT-31](README.md#kit-31) The current tab is marked by colour alone, and the More tab never | minor | fixed | commsgun [CG-61](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-61); glpbuddy [GB-84](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-84); happybabytracker [HB-15](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-15); trackstand [TS-90](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-90) |

### K4

**One page layout** · component, screens

`Page` with `Page.Main` and `Page.Aside` holds the widths of DESIGN 2 and 2.1, the title row and the space under it. The kit's screens and `FormFrame` use it.

**Design documents:** DESIGN 2.1 is applied, not changed; 3.2 and 3.3 (header row and title line); COMPONENTS gets `Page`.

**After the upgrade a tenant:** can replace its own width classes by `Page`, and may name the column of its own Account section (`column`); without it the section stands right.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-06](README.md#kit-06) Kit pages do not follow the two-column decision or the 720 px cap | major | fixed | commsgun [CG-09](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-09), [CG-35](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-35); glpbuddy [GB-54](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-54); happybabytracker [HB-13](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-13), [HB-45](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-45); trackstand [TS-14](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-14), [TS-49](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-49) |
| [KIT-14](README.md#kit-14) A blank 48 px row sits above every title from 768 px up | minor | fixed | commsgun [CG-53](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-53); glpbuddy [GB-63](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-63); happybabytracker [HB-71](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-71) |
| [KIT-15](README.md#kit-15) Page titles sit at different heights | minor | fixed | commsgun [CG-54](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-54); glpbuddy [GB-63](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-63); happybabytracker [HB-72](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-72); trackstand [TS-82](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-82) |
| [KIT-16](README.md#kit-16) The space under the page header is twice the rhythm | minor | fixed | commsgun [CG-55](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-55); glpbuddy [GB-63](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-63); happybabytracker [HB-73](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-73); trackstand [TS-83](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-83) |

### K5

**Form parts** · components, generated pages

`FormActions` (the button row), `Fieldset` (a group with a legend, a hint and a message), `NativeSelect`, and `FormErrorSummary` with the design's words and large links, which moves the focus to the first field its errors name, or to itself when none does. The kit's forms check every field at once, say each refusal at its field, and leave out a hint that the refusal repeats.

**Design documents:** COMPONENTS 2 (summary, the select that the kit did not have), 3 (legend) and 9 (button row).

**After the upgrade a tenant:** names the `field` of each error it gives to `FormErrorSummary`, or the focus goes to the summary: glpbuddy in eight files. trackstand does it already, but gives the first checkbox of "Readout says" the id `readout_metric`. It can use `FormActions`, `Fieldset` and `NativeSelect` for its own forms.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-07](README.md#kit-07) The submit label of Change single sign-on overflows its button | major | fixed | commsgun [CG-36](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-36); glpbuddy [GB-55](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-55); trackstand [TS-20](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-20), [TS-51](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-51), [TS-63](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-63) |
| [KIT-09](README.md#kit-09) The links of the error summary are 18 px high | major | fixed | glpbuddy [GB-42](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-42); trackstand [TS-50](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-50) |
| [KIT-10](README.md#kit-10) The error summary is worded and drawn unlike the design | minor | fixed | glpbuddy [GB-79](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-79); trackstand [TS-79](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-79) |
| [KIT-20](README.md#kit-20) Two styles of label for one kind of group | minor | fixed | commsgun [CG-58](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-58); glpbuddy [GB-81](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-81); happybabytracker [HB-74](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-74); trackstand [TS-86](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-86) |
| [KIT-21](README.md#kit-21) Reset password lays its buttons out unlike other sheets | minor | fixed | commsgun [CG-59](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-59); glpbuddy [GB-82](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-82); trackstand [TS-87](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-87) |
| [KIT-22](README.md#kit-22) Add user checks one field at a time | minor | fixed | commsgun [CG-38](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-38); glpbuddy [GB-59](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-59); happybabytracker [HB-17](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-17); trackstand [TS-88](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-88) |
| [KIT-35](README.md#kit-35) A refusal that belongs to a field is shown at the top of the form | minor | fixed | commsgun [CG-42](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-42); glpbuddy [GB-60](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-60); trackstand [TS-62](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-62) |
| [KIT-43](README.md#kit-43) A field says its rule twice when it is broken | minor | fixed | commsgun [CG-65](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-65); glpbuddy [GB-87](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-87); happybabytracker [HB-48](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-48); trackstand [TS-94](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-94) |
| [KIT-44](README.md#kit-44) The sample asks people to type a date in a code format | minor | fixed | - |
| [KIT-48](README.md#kit-48) Blank fields are refused by the browser's bubble, not by the page | minor | fixed | commsgun [CG-68](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-68); glpbuddy [GB-58](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-58); happybabytracker [HB-43](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-43), [HB-50](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-50); trackstand [TS-59](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-59) |
| [KIT-50](README.md#kit-50) Refused forms have no summary | minor | fixed | commsgun [CG-70](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-70); glpbuddy [GB-42](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-42), [GB-90](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-90); happybabytracker [HB-02](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-02), [HB-18](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-18), [HB-78](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-78); trackstand [TS-99](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-99) |

### K7

**Dialogs and sheets** · components

Names wrap at 200 % text, the header does not shrink, title and Close are on one line, `Dialog` and `AlertDialog` share one box, and the action comes first with the focus on Cancel. A sheet that shows a token once leads to Copy. A refusal never leaves the sheet it was made in.

**Design documents:** COMPONENTS 9 and 14.

**After the upgrade a tenant:** with a helper of its own (happybabytracker, glpbuddy) passes `navigate: false` in it. trackstand puts the action first in its own two dialogs (TS-95), or Cancel comes first there.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-42](README.md#kit-42) At 200 % text a long name pushes a dialog out of its own box | major | fixed | commsgun [CG-64](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-64); trackstand [TS-78](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-78) |
| [KIT-13](README.md#kit-13) The sheet title and the Close button are not on one line | minor | fixed | commsgun [CG-52](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-52); glpbuddy [GB-64](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-64); happybabytracker [HB-49](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-49); trackstand [TS-81](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-81) |
| [KIT-39](README.md#kit-39) The filled button after creating a token is Done | minor | fixed | - |
| [KIT-45](README.md#kit-45) Buttons change sides between dialogs and sheets | minor | fixed | commsgun [CG-66](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-66); glpbuddy [GB-88](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-88); trackstand [TS-95](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-95) |
| [KIT-65](README.md#kit-65) A refused form leaves its sheet when the sheet was opened with a query | minor | fixed | glpbuddy [GB-03](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-03); happybabytracker [HB-83](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-83) |
| [KIT-30](README.md#kit-30) Dialog and AlertDialog differ in padding, corner and text size | polish | fixed | - |

### K9

**Empty and first screens** · component, starter files

`EmptyState`, used where a list is empty and where a person has no access to give; a home page that offers something. The generated specs prove a session on Account and no longer on the home page, which is the tenant's.

**Design documents:** COMPONENTS gets `EmptyState`; the look is the one that COMPONENTS 5 has for an empty-state card.

**After the upgrade a tenant:** can use `EmptyState` for its own lists, and can change its home page for the first time without breaking a generated spec: each does it itself (CG-22, GB-83, HB-69, TS-08).

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-08](README.md#kit-08) A person with no role can open New token but can never create one | major | fixed | - |
| [KIT-18](README.md#kit-18) Empty pages do not invite | minor | fixed | - |
| [KIT-23](README.md#kit-23) The generated home page says the app name twice and offers nothing | minor | fixed | commsgun [CG-22](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-22); glpbuddy [GB-83](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-83); happybabytracker [HB-69](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-69); trackstand [TS-08](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-08) |

### K14

**A form is sent once** · pattern, skill

`savedAs` sends a form once and marks its button as busy until the server answers. The part that does it is exported as `once(submit)` for forms with a helper of their own. The add-screen skill says how a form carries a key, and what the API does with it: `replay` (the kit does it all, and keeps each answer for 90 days) or `own_idempotency_key` (the tenant stores the key with the entry).

**Design documents:** DESIGN 8.2 is applied and gets one sentence, for a second save with other values; COMPONENTS 1 says when a busy button is aria-disabled and when it is disabled.

**After the upgrade a tenant:** gets the guard with the package where `savedAs` is used, and wraps a helper of its own, such as the one copied from the add-screen skill, in `once`. The upgrade does not stop a second Save after a lost answer: glpbuddy marks four methods and adds a migration (GB-01), and happybabytracker waits for its owner (HB-60, question 15).

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-61](README.md#kit-61) A second tap on Save sends the form again | major | fixed | commsgun [CG-72](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-72); glpbuddy [GB-01](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-01); happybabytracker [HB-60](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-60); trackstand [TS-72](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-72), [TS-76](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-76) |

### K15

**The shell steps back when asked** · component

`AppShell` takes `bare` for a screen that needs the whole window while one timed activity runs. A toast is centred on the page's column, not on the window.

**Design documents:** DESIGN 2 (the exception under Frame), COMPONENTS 8 and 10.

**After the upgrade a tenant:** with such a screen sets `bare` in its Layout slot and shows its own way out.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-58](README.md#kit-58) A screen that needs the whole window cannot ask for it | major | fixed | trackstand [TS-02](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-02) |
| [KIT-62](README.md#kit-62) From 768 px a toast is centred on the window, not on the page | polish | fixed | commsgun [CG-73](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-73); glpbuddy [GB-68](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-68); happybabytracker [HB-80](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-80); trackstand [TS-100](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-100) |

### K6

**One wording for one event** · sentences, generated pages

The fixed sentences of DESIGN 8 are exported once and used by the screens, the generated pages and `errors.ts`. Actions keep one name from the button to the submit. Code words leave the screens.

**Design documents:** DESIGN 8.2 (two sentences where nothing was being saved); the new names of buttons in DESIGN 2.1 and COMPONENTS 17.

**After the upgrade a tenant:** updates end-to-end specs that click "Create user", "New token" or "Sign in with SSO", or "Set password" on the Reset password page of Users, or read the old sentences. "Set password" stays on happybabytracker's invite and reset pages; those pass `labels.confirm` until its question 13 is answered.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-11](README.md#kit-11) Fixed sentences are not used, and one event has several | minor | fixed | commsgun [CG-44](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-44); glpbuddy [GB-56](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-56); happybabytracker [HB-33](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-33), [HB-47](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-47); trackstand [TS-58](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-58) |
| [KIT-12](README.md#kit-12) Actions change their name between the button and the form | minor | fixed | commsgun [CG-51](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-51); glpbuddy [GB-59](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-59); trackstand [TS-80](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-80) |
| [KIT-37](README.md#kit-37) One thing has several names | minor | fixed | commsgun [CG-63](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-63); glpbuddy [GB-85](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-85); happybabytracker [HB-75](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-75); trackstand [TS-93](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-93) |
| [KIT-46](README.md#kit-46) Words from the code on people's screens | minor | fixed | commsgun [CG-67](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-67); glpbuddy [GB-89](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-89); happybabytracker [HB-32](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-32); trackstand [TS-96](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-96) |

### K10

**Account knows the account** · contract, screen

`tenantkit.identity.v1.User` gets `sso_linked`; Account shows the state it is in. Change password states its rule and says which password was wrong.

**Design documents:** DESIGN 8.4.

**After the upgrade a tenant:** regenerates its clients on upgrade; the field is additive.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-36](README.md#kit-36) Change password does not say the rule, and its refusal does not say which password is wrong | minor | fixed | commsgun [CG-43](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-43); glpbuddy [GB-61](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-61); happybabytracker [HB-51](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-51); trackstand [TS-61](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-61) |
| [KIT-41](README.md#kit-41) Account offers to link single sign-on to someone who is linked | minor | fixed | commsgun [CG-46](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-46); trackstand [TS-65](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-65) |

### K11

**Sync sheet** · pattern

A method without a display name is shown in words, and the sheet has one filled button.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-27](README.md#kit-27) The sync sheet can show the path of an API method | minor | fixed | - |
| [KIT-28](README.md#kit-28) Two filled buttons in the sync sheet | minor | fixed | trackstand [TS-55](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-55) |

### K16

**Signed-in devices** · component, generated file

One `DevicesSection` for the account page: every session with its device and its time, Sign out for each, and Sign out all other devices.

**Design documents:** PATTERNS P14 and COMPONENTS 17 (the parts of Account) get the section.

**After the upgrade a tenant:** adds one line to `slots/account.ts`; glpbuddy and happybabytracker replace their own list with it, and for commsgun and trackstand it is their choice.

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-63](README.md#kit-63) Every app builds its own list of signed-in devices, or has none | minor | fixed | commsgun [CG-74](https://github.com/davcs86/commsgun/blob/8022215f8637cac9308750be3eebf58ffa253cec/docs/ux-audit/README.md#cg-74); glpbuddy [GB-62](https://github.com/davcs86/glpbuddy/blob/main/docs/ux-audit/README.md#gb-62); happybabytracker [HB-81](https://github.com/davcs86/happybabytracker/blob/main/docs/ux-audit/README.md#hb-81); trackstand [TS-101](https://github.com/davcs86/trackstand/blob/main/docs/ux-audit/README.md#ts-101) |

### K12

**Pressed and disabled controls** · components

`Toggle` draws its check; a disabled `Checkbox` and `Switch` dim whole.

**Design documents:** COMPONENTS 3 (a disabled Checkbox or Switch). COMPONENTS 4 stays: the code follows it.

**After the upgrade a tenant:** with a check of its own in a `Toggle` removes it, or two show: trackstand in "Mute cues" (`ride/+page.svelte:268`).

| Closes | Severity | Status | Seen in tenants as |
|---|---|---|---|
| [KIT-29](README.md#kit-29) Pressed and disabled states differ between controls of one family | polish | fixed | - |

## What the tenants share without a finding in the kit

| What | Seen in | Goes where |
|---|---|---|
| A native select, styled by hand in all four tenants | HB-63 is a fault of one copy; COMPONENTS 2 says that the first user brings the component | K5, `NativeSelect` |
| Menu entries that a person may not use | TS-09, and glpbuddy's own filter | K3, `permission` on `NavEntry` (KIT-25) |
| A new toast while the old one stands | GB-37, HB-30 | K8, the exported toast (KIT-40) |
| A sheet that cannot open replaces the page with an error | GB-04; the same line is in the kit's `DrawerHost`, in the add-screen skill and in commsgun | K8 (KIT-34) |
| A form on a page that keeps its values and says the failure beside its button | GB-02, TS-12, HB-04 | K8 gives the outcome and the sentence. A component for it is left out: the three places look different |
| Groups in the menu | GB-11 | Left out: one tenant only |
| Dates in four formats | CG-02, CG-17, GB-21, HB-20, TS-18 | Rule 9 of DESIGN 9 and the functions of v1.9.0, decided below |
| Straight and curved apostrophes | GB-47, TS-42 | Curved everywhere since v1.9.0, decided below |

## For the owner to decide

### May these rules of the design system change?

**Decided by the owner on 2026-12-23: yes, change these rules and release the kit as v1.7.0.** The answer covers the first table and the rules of K8 and K14 in the second one. The second table was announced to the owner by its size, about 30 rules, and written down here after the answer, so a rule in it that is not wanted is taken out on a word. Of the rules that are marked as an owner decision only one changes, DESIGN 2.1 in the third table, by a new decision of the owner. Words in quotation marks under "Today" are the document's own.

| Rule | | Today | New | Change |
|---|---|---|---|---|
| DESIGN 3.1 | reverses | "the entries are the kit's (Account, Access tokens, and Users and Roles …), then the tenant's own …, then Change theme, then Sign out" | The tenant's own first, then the kit's, Change theme, Sign out | K3 |
| DESIGN 4.3, 8.1; PATTERNS P1, P3 | reverses | "A toast is used only when no sheet is open" | A failed save is told in an alert above the form, in a sheet and on a page. The alert stays in view and Save stays under the finger. Of the failures, a toast tells only an Undo that failed and a sheet that could not open. A success is told as today | K8 |
| COMPONENTS 2 | reverses | The summary is an alert "that takes focus". PATTERNS P1 says "first refused field gets focus" | P1 holds; the summary takes the focus only when none of its errors names a field | K5 |
| COMPONENTS 1 | removes | "busy = label stays, `aria-busy="true"`, `disabled`" | `disabled` goes where the submit is guarded against a second tap, and `aria-disabled` takes its place, so the focus stays. Other buttons keep `disabled` | K14 |
| COMPONENTS 9 | exception | Footer: "Done/Save (56, primary)" | In a sheet that shows something once, Copy is the filled button until it was used | K7 |
| DESIGN 2; COMPONENTS 10 | exception | The shell always draws its navigation and its header row | A screen may ask for the whole window while one timed activity runs, and then shows its own way out | K15 |
| COMPONENTS 9 | changes | Footer: "side by side, equal width, while each has 150 px …; stacked below that" | Side by side while both labels fit, each at least 150 px; otherwise on two lines | K5 |
| DESIGN 3.1; COMPONENTS 10 | changes | Current entry: "`aria-current="page"`, primary colour", in the side navigation with "`--background` fill" | The look of a chosen row: `--accent` fill and a 1 px `--primary` border, in the tab bar around the icon. More is marked when the current page is in its sheet | K3 |
| DESIGN 3.2, 3.3 | changes | "One 48 px row built once and shared" | From 768 px it is drawn only with something in it. The action stands beside the title, the description under both, then 18 px | K4 |
| DESIGN 3.4 | changes | "it renders no 404 or 503 page of its own yet" | It does | K2 |
| COMPONENTS 2 | changes | "The kit ships no select component (its first user brings one)" | It ships `NativeSelect`, with the look described there | K5 |
| COMPONENTS 3 | changes | A radio group's legend is "13.5 px muted" | Every legend has the label style (13.5 / 600) | K5 |
| COMPONENTS 5, 17 | changes | `Collapsible` is a card; Roles is "a `Collapsible` per role" | It also has a row form without a border; Roles is one card with a row per role. (Users and Access tokens as rows is what COMPONENTS 15 asks for today) | K1 |
| COMPONENTS 8 | changes | Toast: "inset 12 px left and right, `bottom: 84px` in both layouts" | From 768 px centred on the page's column; at least 48 px high; no full stop after a phrase | K8, K15 |
| COMPONENTS 19 | changes | "a link, drawn as the outline `Button`"; "N entries wait" | No border while it says Synced, 18 px under the header row; opens the sheet over the page; N counts the rows of the sheet | K13 |
| COMPONENTS 19 | changes | With `deferSignIn`: "that sentence under it and no link" | A button that opens the sheet, with the sentence inside it | K13 |
| PATTERNS P15 | changes | A group row has a `Badge` "N changes", and the title of Discard has the same count; "Update ready" is offered whenever an update is ready | The Badge goes; Discard names the thing and says below how many parts it has; a screen can hold an update back while something runs; "The browser may remove unsent changes" gets "Open the app with a connection to send them." | K13 |
| COMPONENTS 17; DESIGN 2.1 in passing | renames | "New token" | "Create token". Three buttons that the documents do not name change too: "Create user" becomes "Add user", "Set password" on the Reset password page becomes "Reset password", and the button for single sign-on on the sign-in page becomes "Sign in with single sign-on". The decision in 2.1 about the two columns is not touched | K6 |
| COMPONENTS 10 | adds | No rule for an entry without an icon | A small dot stands in its place | K3 |
| COMPONENTS 3 | adds | No rule for a disabled Checkbox or Switch | The label dims too | K12 |
| COMPONENTS 14 | adds | No rule for the focus. (The action before Cancel is what PATTERNS P2 has today) | In a destructive dialog the focus starts on Cancel | K7 |
| PATTERNS P15; DESIGN 8.7 | adds | Two notices of the offline shell | A third title, "This screen can't open here", and a sentence per cause: signed out in another tab, no room left, storage not available | K13 |
| DESIGN 8.2, first table | adds | Six rows | Six more: "No connection. Try again when you're back online." and "Something went wrong on our side. Try again in a moment." where nothing was being saved; "You've been signed out, so this wasn't saved. Sign in, then save again."; "Someone else is signed in on this device."; "No answer. We can't tell whether it worked. Check before you try again."; "This was already saved, with the values from before your change. You can change it in the list." | K6, K8, K14 |
| PATTERNS P1 | adds | No rule for a sheet whose page cannot be loaded | The page stays, and a toast says why, with Try again | K8 |
| DESIGN 8.3; PATTERNS P6 | adds | 503 | 504 is treated like it | K8 |
| DESIGN 8.4 | adds | No rule for Change password | The rule for a password as its hint, and "The current password is wrong" at its field | K10 |
| DESIGN 2 | adds | No order of the layers | Page, sheet and dialog, question, toast | K13 |
| PATTERNS P14; COMPONENTS 17 | adds | Account has no list of devices | It has one, with the words of happybabytracker's approved page | K16 |

The rules that saving, sheets and toasts need beyond the first table:

| Rule | | Today | New | Change |
|---|---|---|---|---|
| DESIGN 4.3, 8.1; PATTERNS P3 | changes | A toast tells a failure whenever no sheet is open | A third failure that a toast tells: a save or an action whose person has left. It offers Sign in when the session had ended | K8 |
| PATTERNS P1 | changes | Saved without JavaScript: "303 redirect to the list with the toast text carried as a message" | The redirect carries a word from a fixed list (`?saved=added`), never the text | K8 |
| PATTERNS P1 | changes | A list's own sheet opens with a shallow `goto`, and its `onClose` is `history.back()` | It opens in a `DrawerHost` of its own, the package's one helper for sheets, closes with `closeDrawer`, and gives the focus back to the tapped link | K8, K14 |
| DESIGN 8.4; PATTERNS P7 | changes | "password cleared" after a sign-in that failed | Cleared when it was wrong; kept when it was not the problem | K8 |
| DESIGN 8.2 | adds | No rule | After "No answer" the list shows what is stored; the load never replaces a typed value and never runs without a connection | K8 |
| DESIGN 8.2 | adds | No rule | An answer moves nobody: whoever has left the form stays where they are, and a toast says what became of it | K8 |
| DESIGN 8.2 | adds | No rule | A redirect to Sign in, and a 401, are never a save. A save, an Undo and an action of the page are made only for the person the page was rendered for: once somebody else is signed in the server refuses them | K8 |
| DESIGN 8.2 | adds | No sentence | A new access token without an answer: "If the token is in the list, revoke it and create another." | K8 |
| DESIGN 8.2 | adds | No sentence | Change password without an answer: "If your current password is refused next time, the new one is already set." | K8 |
| DESIGN 8.2 | adds | No sentence | Refused after the person left: "What you entered was not accepted. Open the form and try again." | K8 |
| DESIGN 8.2 | adds | No sentence | A token whose sheet was closed before the answer: "Token {name} created, but its text was not shown. Revoke it and create another." | K8 |
| PATTERNS P1 | adds | No rule | A page's save shows its toast after the redirect | K8 |
| PATTERNS P1 | adds | No rule | A form is sent once: a second tap while the first waits sends nothing | K14 |
| PATTERNS P1 | adds | No rule | One tap, one sheet: a second tap on its link does nothing, a tap on another link takes its place, a sheet whose page was left while it loaded does not open, and a sheet that still closes is waited for | K14 |
| PATTERNS P1 | adds | No rule | An Undo without an answer offers no Try again, which could undo twice | K8 |
| PATTERNS P1 | adds | No rule | What is typed while a save runs, or while the page loads again, stays | K8 |
| COMPONENTS 8 | adds | No rule | An alert's own step (Sign in, Reload) is an outline button under its text | K8 |
| COMPONENTS 8 | adds | No rule | While a toast leaves, only its buttons take a tap | K8 |

**Decided by the owner on 2026-12-23, later that day: yes to these too.** They came up while the changes were built and reviewed. The answer was given on their description in a message; this table is the record of it. A further small rule that directly fixes a fault is listed in the release notes.

| Rule | | Today | New | Change |
|---|---|---|---|---|
| DESIGN 2.1, an owner decision | adds | Two columns of 448 px from 1280 px, whatever the text size | Enlarged text widens the side nav; both columns then narrow alike, so the page never scrolls sideways | K13 |
| COMPONENTS 14 | adds | No size; the two dialogs differ in width, padding and text size | One box for both: 384 px at most, 16 px from the edges of the window, padding 16 | K13 |
| COMPONENTS 14; PATTERNS P2 | adds | No rule | A question opens with the focus on Cancel, and the second tap of a double tap answers nothing | K13 |
| COMPONENTS 9 | adds | No rule for the place of Close | Close is level with the title, and a long name wraps | K13 |
| COMPONENTS 2 | adds | The hint and the message of a password field stand together | The hint is left out while the message says the same rule | K5 |
| DESIGN 8.4 | adds | No sentence for a password over 1024 bytes | "Use a shorter password" | K10 |
| DESIGN 8.4 | adds | Account offers to link single sign-on, linked or not | It says "This account is linked to single sign-on." with no button, or offers the link | K10 |
| PATTERNS P15 | adds | No limit for "Update ready" | It reloads within 3 seconds, and only after a tap | K13 |
| DESIGN 8.2 | adds | A list that cannot load again after a save gives way to an error page | The old list stays, and the load is tried again | K8 |
| PATTERNS P1 | adds | No rule | A form shows one alert at a time, the newest | K8 |

**Small rules that followed.** Under the same answer: each directly fixes a fault that the audit or a review found, and none touches an owner decision. The release notes list them too.

| Rule | New | Change |
|---|---|---|
| DESIGN 8.2; PATTERNS P1 | A page's own action posts with `postAction`, and `saveFailure` words its result | K8 |
| DESIGN 8.2 | A redirect that a proxy sent is no save either | K8 |
| DESIGN 8.2 | A second press that finds the first still running, and is not answered by it, is "No answer" | K8 |
| DESIGN 4.3 | A refusal about no field, and too many attempts, stand in the alert above the form; Change password does the same | K8 |
| DESIGN 4.3; COMPONENTS 8 | A failure toast offers Sign in or Reload by itself, and its button gives the focus back | K8 |
| DESIGN 10 | A list that comes back without the row that had the focus gives it to the page's title | K8 |
| COMPONENTS 1 | A busy button is `aria-disabled` on every screen of the kit, so it keeps the focus | K8 |
| PATTERNS P1 | A sheet waits for a page that was tapped after it, and opens only if the person stayed | K14 |
| PATTERNS P1 | A list's own pages open in a `DrawerHost` of its own | K14 |
| PATTERNS P7 | Reset password tells every problem, each under its field | K5 |
| DESIGN 8.3 | 503 and 504 say only that the server can't be reached | K2 |
| COMPONENTS, Badge | A name wider than its row wraps inside the badge | K1 |
| COMPONENTS, Tab bar | The mark is never wider than its tab | K3 |
| COMPONENTS, Tab bar | At enlarged text a tab grows to its name, and on a phone narrower than 390 px the names stop growing at 6.2 % of the window's width, so that none runs into the next | K3 |
| COMPONENTS, `FormActions` | A label that wraps stays 6 px clear of its button's edge | K5 |
| COMPONENTS, `AlertDialog` | The focus is on the title where Cancel does not fit into the window | K13 |
| COMPONENTS, `SsoSection` | "Linked" comes from the API only | K10 |
| DESIGN 2 | 18 px under the header row, as between blocks | K13 |
| DESIGN 8.7; PATTERNS P15; COMPONENTS 17 | Each offline notice is the centred card with one sentence and one action; "You are offline" lists the screens with icon and chevron | K13 |
| PATTERNS P15 | A list of offline screens leaves out those that the person may not open | K13 |
| PATTERNS P15 | The sync sheet stays while the update runs; closing it afterwards calls the update off | K13 |
| PATTERNS P15 | When storage fails the page says "Couldn't save." and the shell gives the cause | K13 |
| PATTERNS P15 | A waiting change without a name shows its method in words | K11 |
| DESIGN 4.3; COMPONENTS 8 | A failure toast offers Reload when somebody else has signed in | K8 |
| DESIGN 8.2 | Signing a device out after one's own session has ended: "You've been signed out. Sign in, then try again." | K16 |
| PATTERNS P14 | One's own device first. While one is signed out no other button acts, and a second tap does nothing | K16 |
| COMPONENTS 5 | The lead text stands 4 px under a section's title on Account too | K4 |
| COMPONENTS 8 | An alert's own button stands 12 px under its text | K8 |
| COMPONENTS 9 | A second tap on More taps no row of its sheet | K3 |
| PATTERNS P15 | The sync sheet opens with the focus on its title; Back or another page closes it | K13 |
| PATTERNS P15 | An update also waits while a form under the sheet holds something typed and not stored | K13 |
| PATTERNS P15 | "You are offline" lists what the signed-in person may open, and nothing where nobody has signed in | K13 |
| PATTERNS P15 | The next save that works takes the storage alert away | K13 |

### May a refusal in the sync sheet be a sentence?

**Decided by the owner on 2026-12-24: yes.** Built for v1.9.0.

The sentence stays "This couldn’t be saved to your account: {refusal}. It’s kept here until you discard it." {refusal} is now the sentence that the tenant gives for it, as it gives display names for methods: `refusals` in `lib/offline/collections.ts`, by the name the API gives. A refusal without a sentence is told as before, by its name and its field, for example `title_taken (title)`. Copy details always has the name. DESIGN 8.2 and PATTERNS P15 say so.

A tenant that exports no `refusals` sees no change.

Findings: [KIT-47](README.md#kit-47)

### Should a role say what it allows?

**Decided by the owner on 2026-12-24: yes.** Built for v1.9.0.

A role in `api/acl/roles.yaml` may have a `description` of one line. It is an additive field on `tenantkit.identity.v1.Role`, and it stands under the role's name in the Roles sheet, in Add user and on the Roles page. The kit's own `admin` and `member` come with one in a new tenant. It is optional: a role without one shows its name alone, and a tenant that writes none sees no change. PATTERNS P10 says so.

Findings: [KIT-32](README.md#kit-32)

### One format for dates in every app?

**Decided by the owner on 2026-12-24: yes, one format, built in the kit.** Built for v1.9.0 as rule 9 of DESIGN 9.

"09:37" today, "Yesterday 09:37", "22 Dec, 09:37" this year, "22 Dec 2026" before that. A time of an earlier year keeps its clock while its day is at most 30 days back, "31 Dec 2026, 09:37" (owner, 2026-12-25). "Today" and "Yesterday" as headings. One line names the time zone where it is not the reader's: "Times are in America/Los_Angeles".

The functions are `when`, `dayHeading`, `dayLabel`, `clock`, `zoneLine` and `readerZone` of the UI package, and the kit's own screens use them. The dates of a tenant's own screens (CG-02, CG-17, GB-21, HB-20, TS-18) change when the tenant takes the functions.

### Which apostrophe?

**Decided by the owner on 2026-12-24: curved everywhere.** Built for v1.9.0 in one change of the exported sentences, the kit's screens and the generated pages. DESIGN 9 (6) covers the fixed sentences of DESIGN 8 too, and a test of the kit keeps them so.

An end-to-end spec that reads one of the kit's sentences changes with it. The files that are a tenant's own, such as `error.html`, keep what is in them.
