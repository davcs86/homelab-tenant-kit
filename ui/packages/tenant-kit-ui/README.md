# @hom3lab/tenant-kit-ui

The design system of a tenant-kit tenant UI: design tokens, a light and a dark theme, base components and the
user-management screens. Svelte 5 components on bits-ui, Tailwind CSS 4 and lucide icons, following
shadcn-svelte's conventions. Presentational only: components take data as props and report what the user did
through callbacks; nothing here calls an API, fetches data or stores anything except the theme (a cookie, mirrored
in `localStorage`). The one exception is the browser library `@hom3lab/tenant-kit-ui/offline` (below), for a tenant
with offline screens.

Peer dependencies: `svelte` 5 and `@sveltejs/kit` 3. The consuming app needs Tailwind CSS 4 with its Vite plugin.

The package implements the kit's design system, `ui/design-system/` in the kit repository (vendored into a generated
tenant as `.agents/design-system/`): its rules, the contract of every component below with its sizes
(`COMPONENTS.md`), the flows they make (`PATTERNS.md`), the palette (`PALETTE.md`) and how a UI proves it follows them
(`VERIFICATION.md`). A change to a component changes that contract in the same pull request.

## Styles

The app's CSS entry (for example `src/routes/layout.css`, imported by the root `+layout.svelte`) adds:

```css
@import 'tailwindcss';
@import '@hom3lab/tenant-kit-ui/tailwind.css';
```

and `vite.config` runs Tailwind's plugin before SvelteKit's:

```js
import adapter from '@sveltejs/adapter-node';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({ plugins: [tailwindcss(), sveltekit({ adapter: adapter() })] });
```

Nothing else is needed: `tailwind.css` imports `tokens.css`, maps the tokens onto Tailwind's theme
(`bg-primary`, `text-muted-foreground`, `rounded-lg`, the spacing scale, `font-sans`) and declares an `@source` for
the package's own components, so Tailwind generates their classes from inside `node_modules`.

`@hom3lab/tenant-kit-ui/tokens.css` alone holds the custom properties, for a stylesheet that does not use Tailwind.

`tailwind.css` also loads the fonts, Geist and Geist Mono, from the package's own `@fontsource-variable`
dependencies; the app's bundler serves the font files.

## Tokens

The palette is the only per-tenant input. A tenant restyles the kit by overriding palette tokens after the import,
light and dark, never the fixed tokens or component classes:

```css
:root {
	--primary: oklch(0.53 0.17 38);
	--primary-ink: oklch(0.42 0.12 38);
}
:root[data-theme='dark'] {
	--primary: oklch(0.78 0.13 55);
	--primary-ink: oklch(0.84 0.11 55);
}
:root[data-resolved='dark'] {
	--primary: oklch(0.78 0.13 55);
	--primary-ink: oklch(0.84 0.11 55);
}
@media (prefers-color-scheme: dark) {
	:root:not([data-theme='light']) {
		--primary: oklch(0.78 0.13 55);
		--primary-ink: oklch(0.84 0.11 55);
	}
}
```

A dark override goes in all three dark blocks: the first serves an explicit `dark` choice, the second `auto` once the
theme script has resolved it, the third `auto` without JavaScript. Keep each text and background pair at WCAG AA
contrast (4.5:1; 3:1 for a control's border and the focus ring); the package's tests check its default palette.
`PALETTE_TOKENS` and `FIXED_TOKENS` list the two kinds, `CONTRAST_PAIRS` the pairs, and `contrastRatio` measures
one from sRGB channels. All four also load in Node, without Svelte, from `@hom3lab/tenant-kit-ui/palette`: a
generated UI's `e2e/palette.spec.ts` uses them to hold the tenant's resolved palette to the same pairs and every
fixed token to this package's value.

| Palette token                               | Role                                                                             |
| ------------------------------------------- | -------------------------------------------------------------------------------- |
| `--background`, `--foreground`              | The page and its text                                                            |
| `--card`, `--card-foreground`               | Cards                                                                            |
| `--popover`, `--popover-foreground`         | Dialogs, menus, toasts                                                           |
| `--primary`, `--primary-foreground`         | The main action and its text; `--primary` is also text on the page and on cards  |
| `--primary-ink`                             | Text on `--accent` and on the page: soft-surface links and pressed states        |
| `--secondary`, `--secondary-foreground`     | Secondary buttons and badges                                                     |
| `--muted`, `--muted-foreground`             | Quiet surfaces; hints, descriptions and table headers                            |
| `--accent`, `--accent-foreground`           | Hover and highlighted menu items                                                 |
| `--destructive`, `--destructive-foreground` | Errors and destructive actions; text on a destructive fill                       |
| `--border`                                  | Borders and dividers                                                             |
| `--input`                                   | Form control borders (3:1 against the background)                                |
| `--ring`                                    | The focus outline every control shows (3:1 against background, card and popover) |
| `--overlay`                                 | The backdrop behind a dialog or sheet                                            |
| `--toast-link`                              | A toast's action, on the toast's inverted surface (`--foreground`)               |

| Fixed token                                                             | Value                                                                        |
| ----------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| `--radius`                                                              | 12 px; `rounded-sm` to `rounded-xl` derive from it                           |
| `--radius-xs`, `--radius-input`, `--radius-compact`, `--radius-control` | 4, 8, 10, 12 px                                                              |
| `--radius-card-item`, `--radius-card-summary`, `--radius-card-section`  | 12, 14, 16 px: cards in dense lists, summary and row cards, form and section |
| `--radius-button-lg`, `--radius-sheet`, `--radius-pill`                 | 14, 20, 99 px                                                                |
| `--space-unit`                                                          | Tailwind's spacing step (`p-4` is four units)                                |
| `--target-min`                                                          | 44 px, the minimum target size                                               |
| `--control-height`, `--control-height-lg`, `--control-height-xl`        | 48 px; 56 for a sheet's actions; 52 for a standalone page's primary action   |
| `--font-body`, `--font-code`                                            | Geist and Geist Mono, then the system fonts                                  |
| `--font-size-title`, `--font-size-section`                              | 30 and 18 px, at `--heading-weight` (600)                                    |
| `--font-size-lead`                                                      | 17 px at 600, the line of an empty state                                     |
| `--font-size-body`, `--line-height-body`                                | 15 px at 1.5                                                                 |
| `--font-size-control`, `--control-weight`                               | 15 px at 600                                                                 |
| `--font-size-input`                                                     | 16 px                                                                        |
| `--font-size-secondary`, `--font-size-secondary-sm`                     | 14 and 13.5 px                                                               |
| `--font-size-meta`, `--font-size-meta-sm`                               | 12.5 and 12 px, the text floor                                               |
| `--shadow-menu`, `--shadow-sheet`                                       | Menus and toasts; sheets                                                     |
| `--bp-wide`                                                             | 1280 px, the wide layout (Tailwind's `xl:`)                                  |

## Theme

The theme is `light`, `dark` or `auto` (follows `prefers-color-scheme`), stored in the `tenantkit_theme` cookie and
applied as `data-theme` on `<html>`. The server renders it, and puts `THEME_RESOLVE_SCRIPT` first in `<head>`: that
script sets `data-resolved` to `light` or `dark` before first paint, follows the device's scheme live, and follows a
choice made in another tab. Without JavaScript, the tokens' `prefers-color-scheme` block serves `auto`. Tailwind's
`dark:` variant follows `data-theme` and `data-resolved` (there is no `.dark` class); prefer tokens to it.

```html
<!-- src/app.html -->
<html lang="en" data-theme="%theme%"></html>
```

```ts
// src/hooks.server.ts
import { readTheme, THEME_RESOLVE_SCRIPT } from '@hom3lab/tenant-kit-ui';
import type { Handle } from '@sveltejs/kit';

export const handle: Handle = ({ event, resolve }) => {
	const theme = readTheme(event.request.headers.get('cookie') ?? '');
	return resolve(event, {
		transformPageChunk: ({ html }) =>
			html
				.replace('%theme%', theme)
				.replace('<head>', `<head><script>${THEME_RESOLVE_SCRIPT}</script>`)
	});
};
```

| Export                       | What it does                                                                                       |
| ---------------------------- | -------------------------------------------------------------------------------------------------- |
| `THEMES`, `Theme`            | `['light', 'dark', 'auto']` and its type                                                           |
| `THEME_COOKIE`               | `tenantkit_theme`                                                                                  |
| `readTheme(cookieHeader)`    | The theme in a `Cookie` header or `document.cookie`; anything else is `auto`                       |
| `parseTheme(value)`          | The theme a value names; anything else is `auto`                                                   |
| `setTheme(theme)`            | In the browser: stores the cookie (one year, `Secure` on https) and `localStorage`, and applies it |
| `getTheme()`                 | In the browser: the stored choice                                                                  |
| `themeCookie(theme, secure)` | The cookie string `setTheme` writes                                                                |
| `resolvedTheme()`            | In the browser: `light` or `dark`, the theme the page shows                                        |
| `THEME_RESOLVE_SCRIPT`       | The inline script that sets `data-resolved` before first paint                                     |

Every name above also loads in Node, without Svelte, from `@hom3lab/tenant-kit-ui/theme`, for a tenant's own Node
tests; the functions that need a page take its `document`.

## Components

| Component                  | Notes                                                                                                                                       |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `Button`, `buttonVariants` | Variants `default`, `secondary`, `outline`, `ghost`, `destructive`, `link`; `href` renders a link                                           |
| `Input`, `Label`           |                                                                                                                                             |
| `Field`                    | `label`, `hint?`, `error?`; its `children` snippet gets the `id`, `aria-describedby`, `aria-invalid` to spread on the control               |
| `FormErrorSummary`         | `errors: { field?, message }[]`; "Check the fields with a message.", each error a link to its field; the first refused field gets the focus |
| `Card.*`                   | `Root`, `Header`, `Title` (`level`), `Description`, `Content`, `Footer`                                                                     |
| `Dialog.*`                 | bits-ui's dialog: `Root`, `Trigger`, `Close`, `Content`, `Header`, `Footer`, `Title`, `Description`                                         |
| `Table.*`                  | `Root` (`label` names its scrollable region), `Header`, `Body`, `Row`, `Head`, `Cell`, `Caption`                                            |
| `Badge`                    | Variants `default`, `secondary`, `outline`, `destructive`; a class that sets `--badge-tone` to a token tones its text and border (v1.8)     |
| `Menu.*`                   | A list of actions that opens from a button: `Root`, `Trigger`, `Content`, `Item`, `CheckboxItem`, `Separator` (v1.8)                        |
| `Alert.*`                  | `Root` (`default` is a status, `destructive` an alert), `Title`, `Description`                                                              |
| `Spinner`                  | A labelled status                                                                                                                           |
| `Toaster`, `toast`         | svelte-sonner, styled with the tokens; `toast` clears the toast before it                                                                   |
| `PageHeader`               | `title`, `description?` (under both), `actions?` snippet (beside the title), `back?`, `rule?`; the page's `h1`                              |
| `AppShell`                 | `appName`, `homeHref?`, `user?`, `nav?` and `actions?` snippets, `onSignOut?`; the skip link and `<main>`                                   |
| `cn`                       | Class-name merging for Tailwind                                                                                                             |

The design system's primitives and patterns (v1.2), each specified in `COMPONENTS.md` and `PATTERNS.md`:

| Export                                                                                                                                                                                                          | Notes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Checkbox`, `RadioGroup.*`, `Switch`, `Textarea`, `Toggle`, `ToggleGroup.*`                                                                                                                                     | Native controls where a page must work without JavaScript; chips for filters                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `Collapsible.*`, `Separator`, `Progress`, `Tabs.*`                                                                                                                                                              | Disclosure cards, hairlines, an 8 px progress track, a segmented control                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `Sheet.*`, `AlertDialog.*`                                                                                                                                                                                      | The bottom sheet; the confirm of an irreversible action                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `AppShell` with `entries`, `navModel`, `NavEntry`, `navIcons`, `navGroups`, `NavGroup`                                                                                                                          | Tabs and a More sheet below 768 px, a 225 px side nav from 768 px, from one entry list; an entry's `group` names the group it stands under in the side nav and in More (v1.8); the icons of the kit's own entries and of Home; `bare` leaves the frame out while one timed activity runs                                                                                                                                                                                                                                                                                                                      |
| `FormSheet`, `FormFrame`, `FormCancel`, `DrawerHost`, `drawerRoutes`, `savedAs`, `once`, `failedSave`, `saveFailure`, `postAction`, `loadAgain`, `stillAt`, `isEmbed`, `closeDrawer`, `openDrawer`, `UndoAlert` | A form page opened in a sheet over the list, and the same page without JavaScript (P1); `openDrawer` opens one from a control that is not a link, an action of a `Menu` (v1.8); a form is sent once, `saveFailure` words an answer that was not a save, `postAction` posts an action from the page's own code (a list as one value for each entry), `loadAgain` loads the list after a change, and its promise keeps a button busy until the page shows it, and `stillAt` tells whether the person is still at the form when its answer comes; a list opens its own form pages with a `DrawerHost` of its own |
| `ThemeSheet`, `SetPasswordForm`, `MIN_PASSWORD_LENGTH`, `passwordProblems`, `passwordProblem` (deprecated), `SsoSection`, `SsoOutcome`, `DevicesSection`                                                        | Change theme; a new password and its confirmation (16 characters at least); single sign-on and the signed-in devices on Account                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `Page.*`, `RowList.*`, `FormActions`, `Fieldset`, `NativeSelect`, `EmptyState`                                                                                                                                  | A page's one or two columns, or with `width="fluid"` a workspace whose cards stand in `Page.Grid` (v1.8); things to act on as rows in a card; a form's row of buttons; a group of controls with one legend; a native select; the card of an empty list                                                                                                                                                                                                                                                                                                                                                        |
| `Chart`, `ChartPane`, `ChartSeries`, `ChartPoint`, `ChartCandle`, `ChartLine`                                                                                                                                   | A chart of values over time on TradingView's Lightweight Charts 5 (v1.8): candles, lines, areas and bars in panes that share a time scale, coloured by tokens, with a summary, three zoom buttons and a Chart data table; times in the reader's zone or in `zone`, which it names (v1.9)                                                                                                                                                                                                                                                                                                                             |
| `SENTENCES`                                                                                                                                                                                                     | The fixed sentences of DESIGN 8, by event                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `when`, `dayHeading`, `dayLabel`, `clock`, `zoneLine`, `readerZone`                                                                                                                                             | Dates and times in the one form of DESIGN 9: each takes the instant, now and the time zone and gives the same text on the server and in the browser; `readerZone()` is the browser's zone once the component is mounted, undefined before                                                                                                                                                                                                                                                                                                                                                                     |
| `SyncStatus`, `SyncSheet`                                                                                                                                                                                       | An outbox's status in one word and a count; the sheet of what waits, was refused or is stuck (P15)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |

## Offline

`@hom3lab/tenant-kit-ui/offline` is the browser side of a tenant generated with `ui: {offline: true}`: a local store
and an outbox of writes that a kit-owned route on the UI server replays to the API. Browser only; it imports nothing
from `@hom3lab/tenant-kit-server`.

| Export                                                    | What it does                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| --------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `openStore({app, userId, version, collections, migrate})` | The person's IndexedDB database, one per app and user: `write(fn)` (in one transaction, `put`, `delete` and `enqueue(method, message, {group})`: the local change and its outbox entry commit together or not at all), `read`, `list`, `entries`, `discard`, `destroy`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `createOutbox({app, store, cached, onOtherUser})`         | Drains entries in order, at most 50 entries and 56 000 bytes a batch, to `/offline/outbox`; one tab drains (Web Locks, else a 30 s lease). `status` is a store of `{state, waiting, refused, stuck, persisted, reloadNeeded}` and of `waitingRows`, `refusedRows` and `stuckRows`, the same as rows of the sync sheet; `start`, `stop`, `kick`, `retryStuck(id)`, `refreshIdentity`, and `onApplied(procedure, handler)`, run in the transaction that deletes an applied entry. A 401 pauses it in `sign_in`, drain lease given up, until `/offline/identity` names the same user: it asks at `start`, on `online` and when visible (with `cached: true`, also until the first answer). An upload answered `wrong_user`, or an identity naming another user, ends it for good: entries kept, the store's handle closed, and `onOtherUser(userId)` called, `userId` set only when the server named them |
| `readIdentity`, `writeIdentity`, `Identity`               | The signed-in person cached on the device by `/offline/identity`: a display aid and the database's partition key, never an authority                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `announceIdentity(app, userId)`                           | Tells the app's outboxes in every tab whom the server just named: one in `sign_in`, or of another user, then asks the server itself                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `removeIdentity(app, userId)`                             | Removes the cached identity only if it is still that user's, comparing and deleting in one transaction: a record another tab wrote for someone else stays                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `syncRows(entries)`                                       | The rows of the sync sheet: entries that share a group, a state and a refusal are one                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `OfflineError`                                            | `storage_unavailable` (the browser refused the write: nothing was kept; `reason` says why: `updated` or `signed_out` in another tab, `full`, or `blocked`), `too_large` (an entry above 48 000 bytes encoded, refused at enqueue) or `schema`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |

An entry the route reports refused stays, skipped by the drain, until the person discards it; one that fails on the
server five times in a row is `stuck` and blocks the queue. Network failures, timeouts and `unavailable` never count.
Backoff runs from 2 s, doubling to 5 minutes, with jitter: an enqueue during it waits for its timer, while `online`,
becoming visible, `kick` and `retryStuck` try at once. What the store keeps is plaintext in the browser profile,
and the browser may evict it; `persisted: false` says it declined to keep it.

## Screens

Each screen renders from its props and reports actions through its callbacks; the app makes the API call.
`LoginScreen` is a whole page with its own `<main>`; the others belong inside `AppShell`. Each screen's props type
is exported beside it: `LoginScreenProps`, `AccountScreenProps`, `UsersScreenProps`, `RolesScreenProps`,
`AccessTokensScreenProps`.

| Screen               | Props                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | Callbacks                                                                                                                                                                                                                                                 |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `LoginScreen`        | `appName`, `error?`, `keepPassword?` (the password was not the problem, so `error` leaves it as typed), `fieldErrors? { username?, password? }` (the server's refusal of a field, under it), `busy?`, `ssoAvailable?`, `passwordAvailable?` (default true; false shows the single sign-on button only)                                                                                                                                                                                                                                                                                    | `onSubmit({ username, password })`, `onSso?()`                                                                                                                                                                                                            |
| `AccountScreen`      | `user { username, roles }`, `error?`, `fieldErrors? { current?, next?, confirm? }`, `main?` and `aside?` (snippets: the app's own sections, left and right), `busy?`, `saved?`, `passwordChange?` (default true), `ssoLinkAvailable?`, `ssoLinkBusy?`, `ssoAccountLinked?` (linked: no link is offered; `ssoLinked?` is deprecated), `ssoLinkError?`                                                                                                                                                                                                                                      | `onChangePassword({ current, next })`, after checking that the new password has 16 characters and was entered twice the same; `onLinkSso?()`                                                                                                              |
| `UsersScreen`        | `users[] { id, username, roles, disabled, sso? }` (`sso`: signs in with single sign-on), `roles[]` (a name, or `{ name, description? }`: one line under the name on what the role allows), `createError?`, `disableError?`, `enableError?`, `assignError?`, `revokeError?`, `resetPasswordError?`, `unlinkError?`, `lockedOut?`, `refusedId?`, `busy?`, `created?`, `passwordReset?`, `unlinked?`, `localAccounts?` (default true; false offers enabling and disabling only), `relinkHref?(id)` (Change single sign-on: a `data-drawer` link to the app's form page, for each `sso` user) | `onCreate({ username, password, roles })`, `onDisable(id)`, `onEnable(id)`, `onAssign({ id, role })`, `onRevoke({ id, role })`, `onResetPassword({ id, password })`, `onUnlink?(id)` (Unlink single sign-on, for each `sso` user, after its alert dialog) |
| `RolesScreen`        | `roles[] { name, permissions[], description? }` (read-only: roles come with the app)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |                                                                                                                                                                                                                                                           |
| `AccessTokensScreen` | `tokens[] { id, name, scopes, expiresAt }`, `scopes[]`, `canCreate?` (default true; false where the person's roles give no access that a token could carry: no Create token), `createError?`, `revokeError?`, `busy?`, `created? { name, token }`, `revoked?`                                                                                                                                                                                                                                                                                                                             | `onCreate({ name, scopes, ttl })` (`ttl` in seconds), `onRevoke(id)`, `onDismissCreated()`                                                                                                                                                                |

### Without JavaScript

Every form a screen renders is a real `<form method="POST">`. With JavaScript it calls the screen's callback instead
of posting, as above; without it, it posts to its action, and the page shows the action's answer through the same
props. These optional props say where each form posts and carry what comes back:

| Screen               | Optional props                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `LoginScreen`        | `action?` (posts `username`, `password`; the page itself by default), `ssoAction?` (Sign in with single sign-on posts there; without it the button needs `onSso`), `username?` (kept after a refusal; without `keepPassword` the password is cleared whenever `error` is set), `usernameLabel?` (the first field's label, "Username" unless told, and its name in the kit's sentences: "Incorrect email or password"; v1.8), `options?` (a snippet of the app's own controls between the password and Sign in, such as a `Checkbox` "Remember me"; v1.8), `ssoOptions?` (the same for the single sign-on form, over its button; posted to `ssoAction`) |
| `AccountScreen`      | `action?` (Change password posts `current`, `next`, `confirm`), `ssoLinkAction?` (Link single sign-on posts there)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `UsersScreen`        | `addUserHref?` and `resetPasswordHref?(id)` (Add user and Reset password become links, marked `data-drawer`, to the app's own form pages, which `AppShell`'s drawer opens in a FormSheet; without them the screen's own sheets call `onCreate` and `onResetPassword`), `formActions? { disable?, enable?, unlink? }` (default `?/disable`, `?/enable`, `?/unlink`; each posts `id`, and unlink `username` and `confirmed=yes` once confirmed), `toggled? { id, disabled }` (a disable or enable that went through, shown with Undo), `confirmUnlink? { id, username }` (asks on the page), `unlinkedUsername?` (an unlink that went through)           |
| `AccessTokensScreen` | `newTokenHref?` (Create token becomes a `data-drawer` link to the app's form page; without it the screen's own form calls `onCreate`), `createAction?` (default `?/create`; posts `name`, `scopes`, `ttl`), `revokeAction?` (default `?/revoke`; posts `id`, `name`, and `confirmed=yes` once confirmed), `confirmRevoke? { id, name }` (asks on the page)                                                                                                                                                                                                                                                                                             |

Disable and Enable are direct (no confirm): once the callback's promise answers `true` (the change is stored), or else
the `users` prop shows it, a toast says so with Undo. Revoking a token and unlinking a user's single sign-on cannot be
undone, so each asks first, in an alert dialog with JavaScript and on the page without.

### How screens learn the outcome

A screen never treats a callback's return as success, but for a promise of `true` from `onDisable` and `onEnable`
(Users). A form, sheet or dialog that submits through a callback keeps
its input, and the sheet or dialog stays open, until the app reports the outcome through props:

- `busy`: a call is in flight; submit buttons are disabled.
- `error` (Login, Account), or one error prop per action (Users, AccessTokens): the call failed, and every field
  keeps its value. A per-action error shows only with its action: Users shows `createError` in Add user,
  `resetPasswordError` in Reset password, `assignError` and `revokeError` in the roles sheet, and `disableError`
  and `enableError` in the row of `refusedId`, which opens and comes into view, or above the list without it; AccessTokens shows `createError` with the new-token form and `revokeError` in the
  revoke dialog.
- `lockedOut` (Users): the last disable or role revocation was refused because no enabled user would be left to
  manage users. It shows its own message, in the roles sheet when that is open, and otherwise as
  `disableError`.
- The success signal for the action: `saved` (Account, change password), `created` and `passwordReset` (Users),
  `revoked` (AccessTokens revoke). Set it to `false` when the call starts and to `true` when it succeeds. The
  change to `true` acts as follows:
  - `saved` empties the three password fields.
  - `created` closes Add user and empties its username, both passwords and its roles.
  - `passwordReset` closes Reset password and empties both passwords.
  - `revoked` closes the revoke dialog.

  On AccessTokens, a new `created` token empties the form's name and scopes.

- A sheet's password fields are emptied whenever it closes, for any reason: the success signal, Escape, Cancel or
  the close button. Its other fields stay until it next opens, when Add user starts empty.
- The users list is the only source of the role checkboxes: a click calls `onAssign` or `onRevoke` and the box
  stays as the `users` prop says until the app passes the updated list.
- Direct actions (disable, enable, assign, revoke a role) need no confirm; the updated `users` prop is their outcome.

`AccessTokensScreen` shows `created.token` only while the prop holds it, with a copy action, and never stores it.
Its Done action calls `onDismissCreated()`; the app then clears `created`.

## Tests

From `ui/`:

```sh
pnpm install --frozen-lockfile
pnpm --filter @hom3lab/tenant-kit-ui exec playwright install --with-deps chromium
pnpm check && pnpm lint && pnpm test && pnpm build
```

Component tests run in Chromium through Vitest's browser mode, with an axe check in the light and the dark theme.
A machine whose Chromium is not the build the pinned Playwright expects sets `PW_CHROMIUM` to its executable.
