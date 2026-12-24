# Tenant kit: UX/UI audit of the reference tenant

This is the kit as a tenant receives it: the reference tenant (`testdata/configs/api-ui-local-sso.yaml` with
`testdata/reference/overlay`), generated from this checkout, in the default grey palette.

**Progress.** Everything below is fixed: in v1.7.0, and the two points that waited for the owner (KIT-32, KIT-47) in
v1.8.0. The text that follows describes the kit as it was audited, v1.6.0; each finding says what was built.

The foundations hold. Fields, sheets, alerts, radio rows and dark mode are consistent, targets are large, and axe finds
nothing but on the two bare error pages. Those parts must be kept as they are.

What is weak is around them:

1. **Lists fail on the phone they were designed for.** Users and Access tokens are tables that push every action off the
   right edge, and a refused Disable is said where nobody is looking (KIT-01, KIT-02, KIT-33). The design system already
   asks for rows in a card. The sample that tenants copy has the same fault (KIT-26).
2. **There are no error pages** (KIT-03).
3. **The navigation does not say where you are**, and most of its entries have a hole where an icon belongs (KIT-04,
   KIT-05).
4. **The shell sets no page width**, so the kit's own pages break its two-column decision and every tenant invents one
   (KIT-06).
5. **Large text and a long name break a dialog** (KIT-42).
6. **One event has several sentences**, and actions change name between the button and the form (KIT-11, KIT-12).
7. **A lost save is announced as saved** when the session ended while a form was open (KIT-66).
8. **A stored save can be told as not saved** when its answer is lost (KIT-67).
9. **A form can be sent twice** while the server is slow, since nothing shows that a save is running (KIT-61). In a long
   sheet a failed save is told above the visible part (KIT-64).

Several findings are one missing component each: `Page`, a row form of
`Collapsible`, `EmptyState`, `ErrorScreen`, `FormActions`, `Fieldset` and `DevicesSection`.

Error states and toasts have views of their own (`…-err-…`, `…-toast-…`, `error-…`). Where the server could not be made to
fail safely its answer was simulated in the browser; the title says so. Not captured: the message for a copy that the
browser refuses. 200 % text was checked by script on the 39 screens without an error or a toast, and is pictured where
it breaks.

The reference tenant has no offline part. The screens named "offline" are trackstand's pictures of the kit's offline
code. The toast position and the two device lists come from glpbuddy and happybabytracker. Each of these views says so.

Not covered: Safari and Firefox, real devices, screen readers and the LDAP-only sign-in.

## Tracker

| Severity | open | fixed | kit | deferred | rejected | total |
|---|---|---|---|---|---|---|
| critical | 0 | 5 | 0 | 0 | 0 | 5 |
| major | 0 | 15 | 0 | 0 | 0 | 15 |
| minor | 0 | 43 | 0 | 0 | 0 | 43 |
| polish | 0 | 5 | 0 | 0 | 0 | 5 |

## Consolidated: one cause, several screens

| Finding | Owner | Screens | Same cause as |
|---|---|---|---|
| [KIT-01](README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are | kit | 9 | - |
| [KIT-02](README.md#kit-02) On a phone the Revoke button of an access token is off screen | kit | 4 | - |
| [KIT-03](README.md#kit-03) Three bare pages stand in for the error pages | kit | 3 | - |
| [KIT-04](README.md#kit-04) The current page is not marked in the navigation | kit | 30 | - |
| [KIT-05](README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes | kit | 59 | - |
| [KIT-06](README.md#kit-06) Kit pages do not follow the two-column decision or the 720 px cap | kit | 23 | - |
| [KIT-07](README.md#kit-07) The submit label of Change single sign-on overflows its button | kit | 3 | - |
| [KIT-11](README.md#kit-11) Fixed sentences are not used, and one event has several | kit | 6 | - |
| [KIT-12](README.md#kit-12) Actions change their name between the button and the form | kit | 15 | - |
| [KIT-13](README.md#kit-13) The sheet title and the Close button are not on one line | kit | 19 | - |
| [KIT-14](README.md#kit-14) A blank 48 px row sits above every title from 768 px up | kit | 34 | - |
| [KIT-15](README.md#kit-15) Page titles sit at different heights | kit | 4 | - |
| [KIT-16](README.md#kit-16) The space under the page header is twice the rhythm | kit | 5 | - |
| [KIT-20](README.md#kit-20) Two styles of label for one kind of group | kit | 6 | - |
| [KIT-23](README.md#kit-23) The generated home page says the app name twice and offers nothing | kit | 1 | - |
| [KIT-24](README.md#kit-24) A phone tab bar with one tab | kit | 24 | - |
| [KIT-31](README.md#kit-31) The current tab is marked by colour alone, and the More tab never | kit | 3 | - |
| [KIT-32](README.md#kit-32) Nothing says what a role allows where it is given | kit | 4 | - |
| [KIT-35](README.md#kit-35) A refusal that belongs to a field is shown at the top of the form | kit | 4 | - |
| [KIT-37](README.md#kit-37) One thing has several names | kit | 9 | - |
| [KIT-40](README.md#kit-40) Toasts end with and without a full stop, and differ in height | kit | 7 | - |
| [KIT-43](README.md#kit-43) A field says its rule twice when it is broken | kit | 3 | - |
| [KIT-44](README.md#kit-44) The sample asks people to type a date in a code format | kit | 3 | - |
| [KIT-45](README.md#kit-45) Buttons change sides between dialogs and sheets | kit | 3 | - |
| [KIT-46](README.md#kit-46) Words from the code on people's screens | kit | 5 | - |
| [KIT-48](README.md#kit-48) Blank fields are refused by the browser's bubble, not by the page | kit | 3 | - |
| [KIT-50](README.md#kit-50) Refused forms have no summary | kit | 4 | - |
| [KIT-56](README.md#kit-56) The offline pages are bare | kit | 4 | - |
| [KIT-61](README.md#kit-61) A second tap on Save sends the form again | kit | 3 | - |
| [KIT-63](README.md#kit-63) Every app builds its own list of signed-in devices, or has none | kit | 2 | - |

## Critical

### KIT-01

**On a phone the actions of a user are off screen, and scrolling to them hides whose they are** · usability · kit · **fixed**

- **Seen:** At 390 px the Users table is 541 px wide in a 358 px region with no sign that it scrolls. Before scrolling only a sliver of a button shows; after scrolling the usernames are gone, so five "Disable" buttons in a column name nobody. The buttons stack, which makes each row 168 to 273 px tall. At 768 px the column is still cut by 30 px. At 1280 px five buttons fill the row: one "Disabled" badge is enough to push Disable to a second line for three other people. At 200 % text only the first column is left.
- **Why it matters:** An administrator with a phone sees a list with nothing to do in it. Disabling an account is the urgent job of this page.
- **Fix:** Rows in one card (COMPONENTS 15 already asks for it), one native disclosure per user, so it works without JavaScript. Closed: username 15/600, a muted line with the roles and "Single sign-on" where it applies, a Disabled badge only when disabled. Open: Roles, Reset password, Change single sign-on, Unlink single sign-on and Disable or Enable as a wrapping row of 48 px sm buttons under the name. The same at every width: one more click on a desktop, in exchange for a list that can be read. Roles, passwords and Unlink keep their sheets and dialog, and focus returns to the button in the open row; Disable keeps its toast with Undo. Collapsible gets a row form without border, radius or fill of its own, with a hairline between rows (adds to COMPONENTS 5), so that no card stands in a card.
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/UsersScreen.svelte
- **Resolution:** Built as written.
- **Screens:** [Users](screens/admin-users/README.md), [Toast: user disabled, with Undo](screens/admin-users-toast-disabled/README.md), [Toast: after Undo](screens/admin-users-toast-undone/README.md) (phone-390-light, phone-390-dark, tablet-768-light), [Toast: user added (answer simulated)](screens/admin-users-toast-added/README.md) (phone-390-light, phone-390-dark, tablet-768-light), [Toast: single sign-on unlinked (answer simulated)](screens/admin-users-toast-unlinked/README.md) (phone-390-light, phone-390-dark, tablet-768-light), [Toast: password reset (answer simulated)](screens/admin-users-toast-password/README.md) (phone-390-light, phone-390-dark, tablet-768-light), [Disable refused: the last administrator](screens/admin-users-err-lockout/README.md) (phone-390-light, phone-390-dark, tablet-768-light), [Role removal refused: the last administrator](screens/admin-users-err-roles/README.md) (desktop-1280-light), [Disable, the app cannot be reached](screens/admin-users-err-unreachable/README.md) (phone-390-light, phone-390-dark, tablet-768-light)

### KIT-02

**On a phone the Revoke button of an access token is off screen** · usability · kit · **fixed**

- **Seen:** At 360 px nothing of Revoke shows; at 390 px a 9 px sliver does (the table is 441 px wide in 358 px). Once scrolled to, the token names are cut instead. Expiry dates break over three lines ("Dec / 23, / 2027").
- **Why it matters:** Revoking a leaked token is urgent and the control looks like a rendering fault.
- **Fix:** Rows in one card: the name 15/600, then "items.read" and "Expires Dec 23, 2027" as one muted line that wraps only between the two, and Revoke (outline) at the end of the row.
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/AccessTokensScreen.svelte
- **Resolution:** Built as written.
- **Screens:** [Access tokens, listed](screens/tokens-list/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Revoke dialog](screens/tokens-revoke/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Revoke dialog, the app cannot be reached](screens/tokens-revoke-err/README.md) (phone-390-light, phone-390-dark), [After a token is revoked](screens/tokens-revoked/README.md) (phone-390-light, phone-390-dark)

### KIT-33

**A refused Disable is silent when the list is scrolled** · state · kit · **fixed**

- **Seen:** Disabling the last administrator, or anyone while the app cannot be reached, puts the reason in an alert above the list. At 390 px the pressed button is at 397 px and the alert at -445 px; at 768 px the alert is off screen too once the person has scrolled to the row. Nothing else changes and there is no toast.
- **Why it matters:** An administrator who has to lock someone out can walk away believing it is done.
- **Fix:** With KIT-01 the action is in the open row, so the refusal is an alert in that row, above the buttons, and the row is scrolled into view if it is not. Without JavaScript the page returns with that row open.
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/UsersScreen.svelte:336
- **Resolution:** Built as written.
- **Screens:** [Disable refused: the last administrator](screens/admin-users-err-lockout/README.md) (phone-390-light, phone-390-dark), [Disable, the app cannot be reached](screens/admin-users-err-unreachable/README.md) (phone-390-light, phone-390-dark, tablet-768-light)

### KIT-51

**A question asked from the More sheet opens behind it** · state · kit · **fixed**

- **Seen:** With unsent changes, Sign out in the phone's More sheet opens "Sign out with unsent changes?" underneath that sheet. The screen gets darker and nothing else changes. The question has the focus and stands at 321 to 523 px; the sheet covers it from 317 px down. Both have z-index 50, and the sheet is later in the page.
- **Why it matters:** The person cannot sign out and is not told why; a screen reader is in a dialog that cannot be seen.
- **Fix:** AlertDialog, its overlay and its content, gets the layer above Sheet and Dialog (z-60; they keep 50), so that a question always stands on what asked it. The sheet stays open under it, and Stay returns the focus to Sign out. DESIGN 2 gets one line with the layers: page, sheet and dialog, question, toast.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/alert-dialog/alert-dialog-content.svelte:15,21; sheet/sheet-content.svelte:9,44; ui/design-system/DESIGN.md
- **Resolution:** Built. The second tap of a double tap on what opened a question answers nothing.
- **Screens:** [Sign out with unsent changes, from the More sheet](screens/offline-sign-out/README.md) (phone-390-light, phone-390-dark)

### KIT-66

**After the session has ended, a save that was lost is announced as saved** · state · kit · **fixed**

- **Seen:** savedAs takes every redirect for a success, and without a session the answer to a save is a redirect to /login. The sheet closes with what was typed, the sign-in page opens, and after signing in the app says "Item saved". Tried by dropping the cookie while a sheet was open: "Item saved" and "User added" here, "User added" on commsgun and trackstand, "Entry added" for a bottle on happybabytracker, "Dose logged" on glpbuddy. Nothing was stored in any of them. Undo does the same: "Entry restored" on happybabytracker, and the entry is still gone. The actions on a page (Disable, Enable, roles, Unlink, Revoke, Change password) say nothing false, but nothing at all either: the person lands on Sign in, then on Home (read in the code).
- **Why it matters:** The person has it in writing that the entry exists. A feed, a dose or a user is missing, and nobody looks for it.
- **Fix:** A redirect to the path /login, or an error 401, means that nothing was saved. The sheet and every value stay, and the alert says "You've been signed out, so this wasn't saved. Sign in, then save again." with a link Sign in that opens in a new tab. The next Save first asks who is signed in now: a small generated route, GET /api/session, answers with the username (the hooks already answer 401 under /api/ without a session). Nobody: the same alert. The same person: the save goes on. Somebody else: nothing is sent, and the alert says "Someone else is signed in on this device." with Reload, the words that the offline screens have; if the question itself gets no answer, nothing was sent, and the sentence for no connection or a failing server applies; without this check the fix would send one person's entry into another person's account. The package exports saveFailure(result, online): it returns the title, the sentence and whether to offer Sign in, and nothing for a save or a refusal. savedAs, Undo, FormFrame as a page (KIT-38), the helper in the add-screen skill, and the page actions use it, each where it shows its other failures; a failed Undo offers Sign in instead of Try again. happybabytracker and glpbuddy use it in their own helpers in place of their copies of the sentences. DESIGN 8.2 gets the row. Tests: drop the cookie, save, find the sheet open and no toast; sign in as somebody else, save, find nothing sent. Not known: whether a new tab shares the cookie with an installed app on an iPhone. The sentence stays true if it does not; it needs a try on a device.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/drawer.ts:176 (failedSave takes only a string), 192, 263 to 276; go/scaffold/templates/ui/kit/ui/src/routes/(app)/admin/users/+page.svelte.tmpl (send), account/tokens/+page.svelte.tmpl (revoke), account/+page.svelte.tmpl (changePassword); go/scaffold/templates/base/kit/.agents/skills/add-screen/SKILL.md.tmpl:221; ui/design-system/DESIGN.md 8.2; new: go/scaffold/templates/ui/kit/ui/src/routes/api/session/+server.ts.tmpl
- **Resolution:** Built, and more strictly: the server refuses a save, an Undo or an action once somebody else has signed in. A plain `use:enhance`, a `fetch` of the app and a page without JavaScript are not covered.
- **Screens:** [After signing in again: a save that never happened is announced](screens/session-ended/README.md)

## Major

### KIT-03

**Three bare pages stand in for the error pages** · state · kit · **fixed**

- **Seen:** An unknown address and a page without permission show two lines of unstyled 16 px text against the top left edge: "404 Not Found", "403 You do not have access to this". axe on both: no document title (serious), no main landmark. With the API unreachable every page is the framework's own centred "503 | The service is not responding, try again soon", in another font. None of the three has a link or a button. DESIGN 8.3 asks for one Not found page for unknown and no access, and 3.4 records that the kit has neither page yet.
- **Why it matters:** A stale link or a short outage leaves the person with the browser's Back button and no word on whether they are still signed in.
- **Fix:** Two pages, because two things fail. (1) One generated +error.svelte at the root, drawing a new ErrorScreen (one centred card outside the shell, as DESIGN 3.4 asks: h1, one sentence, one action). 404 and 403: "Page not found", "It may have moved, or you may not have access to it.", "Go to the home page". 503: "Can't reach the server", "You are still signed in. Try again in a moment.", "Try again". Any other status: "Something went wrong", the kit's message for it, "Try again". Without a connection (navigator.onLine is false, also when SvelteKit reports a status of its own): "No connection", "Try again when you're back online.", "Try again", which loads the data again and not the page. A tenant with offline screens lists them there, as KIT-56 does. (2) With the API down the session check fails before any route is chosen, and it must keep failing there (letting the request through would serve pages without a check). SvelteKit answers that with the static error.html, so the kit generates one: the same card and words that hold for every status it can carry ("This page can't be shown", the message, "Try again"), in the device's own system colours, because the app's stylesheet and theme do not reach that file. Both files are the tenant's own, written once like app.html: an upgrade refuses to write a kit file where a tenant has its own, and one tenant has both already. A tenant with its own pages keeps them; the others get these. ErrorScreen stays in the package.
- **Code:** go/scaffold/templates/ui/tenant/ui/src/routes (no +error.svelte), go/scaffold/templates/ui/tenant/ui/src (no error.html), go/scaffold/repo.go (tenantFilesSince)
- **Resolution:** Built as written.
- **Screens:** [Unknown page, signed in](screens/not-found/README.md), [A page while the API is unreachable](screens/error-api-down/README.md), [Users, opened by a person without that permission](screens/error-no-access/README.md)

### KIT-04

**The current page is not marked in the navigation** · usability · kit · **fixed**

- **Seen:** In the default light palette the current item is a --background fill on a --card bar. Both are oklch(1 0 0), so on /account, /admin/users and /admin/roles every entry looks the same. In dark the marker is a fill darker than the bar. The More sheet changes only the text colour, from --foreground to --primary: 1.10:1 in light, 1.21:1 in dark.
- **Why it matters:** A person cannot tell where they are, on every page from 768 px up, in every tenant that keeps the default palette.
- **Fix:** Use the selected look the kit already has for a radio row and a pressed chip: --accent fill and a 1 px --primary border, in the side navigation and in More. The border, not the fill, carries it (--accent on --card is 1.09:1); hover stays the fill alone. Changes COMPONENTS 10.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/app-shell/app-shell.svelte:101
- **Resolution:** Built as written.
- **Screens:** [Account](screens/account/README.md) (tablet-768-light, desktop-1280-light, desktop-1920-light), [More sheet](screens/more-sheet/README.md), [Users](screens/admin-users/README.md) (tablet-768-light, desktop-1280-light, desktop-1920-light), [Add user, as a page](screens/admin-users-add-page/README.md) (tablet-768-light, desktop-1280-light, desktop-1920-light), [Roles](screens/admin-roles/README.md) (tablet-768-light, desktop-1280-light, desktop-1920-light), [Access tokens, none yet](screens/tokens/README.md) (tablet-768-light, desktop-1280-light, desktop-1920-light), [Access tokens, listed](screens/tokens-list/README.md) (tablet-768-light, desktop-1280-light, desktop-1920-light), [Change password, wrong current password](screens/account-err-current/README.md) (tablet-768-light, desktop-1280-light), [Change password, the two do not match](screens/account-err-mismatch/README.md) (tablet-768-light, desktop-1280-light), [Change password, saved (answer simulated)](screens/account-saved/README.md) (tablet-768-light, desktop-1280-light), [Account, linking single sign-on refused](screens/account-err-sso/README.md) (tablet-768-light, desktop-1280-light), [Account, single sign-on linked](screens/account-sso-linked/README.md) (tablet-768-light, desktop-1280-light), [Toast: user disabled, with Undo](screens/admin-users-toast-disabled/README.md) (tablet-768-light, desktop-1280-light), [Toast: after Undo](screens/admin-users-toast-undone/README.md) (tablet-768-light, desktop-1280-light), [Toast: user added (answer simulated)](screens/admin-users-toast-added/README.md) (tablet-768-light, desktop-1280-light), [Toast: single sign-on unlinked (answer simulated)](screens/admin-users-toast-unlinked/README.md) (tablet-768-light, desktop-1280-light), [Toast: password reset (answer simulated)](screens/admin-users-toast-password/README.md) (tablet-768-light, desktop-1280-light), [Disable refused: the last administrator](screens/admin-users-err-lockout/README.md) (tablet-768-light, desktop-1280-light), [Role removal refused: the last administrator](screens/admin-users-err-roles/README.md) (tablet-768-light, desktop-1280-light), [Disable, the app cannot be reached](screens/admin-users-err-unreachable/README.md) (tablet-768-light, desktop-1280-light), [Add user sheet, the username is taken](screens/admin-users-add-err-taken/README.md) (tablet-768-light, desktop-1280-light), [Add user sheet, the passwords differ](screens/admin-users-add-err-mismatch/README.md) (tablet-768-light, desktop-1280-light), [Add user sheet, the server fails (simulated)](screens/admin-users-add-err-failed/README.md) (tablet-768-light, desktop-1280-light), [Add user page, the server fails: a toast (simulated)](screens/admin-users-add-page-err-failed/README.md) (tablet-768-light, desktop-1280-light), [Reset password sheet, too short](screens/admin-users-password-err/README.md) (tablet-768-light, desktop-1280-light), [Change single sign-on sheet, refused](screens/admin-users-relink-err/README.md) (tablet-768-light, desktop-1280-light), [New access token sheet, refused](screens/tokens-new-err-blank/README.md) (tablet-768-light, desktop-1280-light), [The new token, shown once (answer simulated)](screens/tokens-created/README.md) (tablet-768-light, desktop-1280-light), [Revoke dialog, the app cannot be reached](screens/tokens-revoke-err/README.md) (tablet-768-light, desktop-1280-light), [After a token is revoked](screens/tokens-revoked/README.md) (tablet-768-light, desktop-1280-light)

### KIT-05

**Most navigation entries have no icon and leave a hole where it goes** · consistency · kit · **fixed**

- **Seen:** Account, Access tokens, Users and Roles are drawn with an empty 18 px box in the side navigation and 20 px in More, while Change theme and Sign out have icons. The two utilities stand out and the pages recede. Tenants copy the pattern: their own entries have none either.
- **Why it matters:** The list is harder to scan and looks unfinished on every page.
- **Fix:** The package exports the icons of the kit's own entries and of Home (navIcons), the generated layout passes them, and an entry without an icon gets a small dot, so the column never has a hole. The layout cannot import an icon library itself: ui/package.json is the tenant's and need not have one. nav.ts is typed NavEntry[], so a tenant can give an icon and mark an entry primary, which its type forbids today; a tenant with entries of its own adds @lucide/svelte at the kit's version, as one already does.
- **Code:** go/scaffold/templates/ui/kit/ui/src/routes/(app)/+layout.svelte.tmpl
- **Resolution:** Built as written.
- **Screens:** [Home, as generated](screens/home/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Account](screens/account/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [More sheet](screens/more-sheet/README.md), [Change theme sheet](screens/theme-sheet/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Users](screens/admin-users/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add user sheet](screens/admin-users-add/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add user, as a page](screens/admin-users-add-page/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add user sheet, refused](screens/admin-users-add-refused/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Roles sheet of a user](screens/admin-users-roles/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Reset password sheet](screens/admin-users-password/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Change single sign-on sheet](screens/admin-users-relink/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Unlink single sign-on dialog](screens/admin-users-unlink/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Roles](screens/admin-roles/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Access tokens, none yet](screens/tokens/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [New access token sheet](screens/tokens-new/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [New access token sheet, a person with no role](screens/tokens-new-no-scopes/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Access tokens, listed](screens/tokens-list/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Revoke dialog](screens/tokens-revoke/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: buttons](screens/gallery-buttons/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: badges and alerts](screens/gallery-badges-and-alerts/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: cards](screens/gallery-cards/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: fields](screens/gallery-fields/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: choices](screens/gallery-choices/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: disclosure and progress](screens/gallery-disclosure-and-progress/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: table and headers](screens/gallery-table-and-headers/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: error summary](screens/gallery-error-summary/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: dialog](screens/gallery-dialog/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: toast with Undo](screens/gallery-toast/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Record list](screens/records/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Record list, Edit sheet](screens/records-edit/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Wide form](screens/form/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Wide form, refused](screens/form-refused/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Long page](screens/long/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Sync statuses](screens/sync-statuses/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Sync sheet](screens/sync-sheet/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Change password, wrong current password](screens/account-err-current/README.md) (tablet-768-light, desktop-1280-light), [Change password, the two do not match](screens/account-err-mismatch/README.md) (tablet-768-light, desktop-1280-light), [Change password, saved (answer simulated)](screens/account-saved/README.md) (tablet-768-light, desktop-1280-light), [Account, linking single sign-on refused](screens/account-err-sso/README.md) (tablet-768-light, desktop-1280-light), [Account, single sign-on linked](screens/account-sso-linked/README.md) (tablet-768-light, desktop-1280-light), [Toast: user disabled, with Undo](screens/admin-users-toast-disabled/README.md) (tablet-768-light, desktop-1280-light), [Toast: after Undo](screens/admin-users-toast-undone/README.md) (tablet-768-light, desktop-1280-light), [Toast: user added (answer simulated)](screens/admin-users-toast-added/README.md) (tablet-768-light, desktop-1280-light), [Toast: single sign-on unlinked (answer simulated)](screens/admin-users-toast-unlinked/README.md) (tablet-768-light, desktop-1280-light), [Toast: password reset (answer simulated)](screens/admin-users-toast-password/README.md) (tablet-768-light, desktop-1280-light), [Disable refused: the last administrator](screens/admin-users-err-lockout/README.md) (tablet-768-light, desktop-1280-light), [Role removal refused: the last administrator](screens/admin-users-err-roles/README.md) (tablet-768-light, desktop-1280-light), [Disable, the app cannot be reached](screens/admin-users-err-unreachable/README.md) (tablet-768-light, desktop-1280-light), [Add user sheet, the username is taken](screens/admin-users-add-err-taken/README.md) (tablet-768-light, desktop-1280-light), [Add user sheet, the passwords differ](screens/admin-users-add-err-mismatch/README.md) (tablet-768-light, desktop-1280-light), [Add user sheet, the server fails (simulated)](screens/admin-users-add-err-failed/README.md) (tablet-768-light, desktop-1280-light), [Add user page, the server fails: a toast (simulated)](screens/admin-users-add-page-err-failed/README.md) (tablet-768-light, desktop-1280-light), [Reset password sheet, too short](screens/admin-users-password-err/README.md) (tablet-768-light, desktop-1280-light), [Change single sign-on sheet, refused](screens/admin-users-relink-err/README.md) (tablet-768-light, desktop-1280-light), [New access token sheet, refused](screens/tokens-new-err-blank/README.md) (tablet-768-light, desktop-1280-light), [The new token, shown once (answer simulated)](screens/tokens-created/README.md) (tablet-768-light, desktop-1280-light), [Revoke dialog, the app cannot be reached](screens/tokens-revoke-err/README.md) (tablet-768-light, desktop-1280-light), [After a token is revoked](screens/tokens-revoked/README.md) (tablet-768-light, desktop-1280-light), [Toast: record saved](screens/records-toast-saved/README.md) (tablet-768-light, desktop-1280-light)

### KIT-06

**Kit pages do not follow the two-column decision or the 720 px cap** · layout · kit · **fixed**

- **Seen:** Between 768 and 1279 px DESIGN 2 caps a list at 720 px: at 1024 px Users is 767 px wide. From 1280 px section 2.1 (owner decision) asks for a centred 920 px block of two 448 px columns, task left, context right, forms included. Users, Roles and Access tokens run the full 1023 px (1663 px at 1920), Account is one 448 px column against the left edge, and the form pages stretch each field to 920 px instead of keeping them in the left column. The Items sample is capped at 720 px but its button is not, so "Add item" stands 300 px past the list.
- **Why it matters:** The eye has to travel across blank space to match a person with an action. Tenants inherit no width from the shell, so each invents its own.
- **Fix:** A Page component with the block built in: one column to 1279 px (720, or 448 for a form), then 448 + 24 + 448 centred, with Page.Main and Page.Aside; the title row spans both, and so does any other child of Page: controls, an alert, a table. FormFrame keeps its 920 px block and offers the same two columns: a form without optional fields uses the left one only, one with its own grid keeps it. Column map: Users left, its note under the title as P14 has it (owner decision, 2026-12-17); Roles and Access tokens left, their note right; Account: roles and password left, single sign-on and the tenant's sections right; Add user: username and passwords left, Roles right, buttons last on the left. A right column with little in it is accepted by 2.1. A tenant's section may name its column (`column: 'main'` in account-sections; right without it), because an approved design can have it on the left.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/app-shell/app-shell.svelte:153; ui/packages/tenant-kit-ui/src/lib/patterns/FormFrame.svelte
- **Resolution:** Built. With enlarged text both columns narrow alike, by a new decision of the owner (DESIGN 2.1).
- **Screens:** [Account](screens/account/README.md) (desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Users](screens/admin-users/README.md) (desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add user, as a page](screens/admin-users-add-page/README.md) (desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Roles](screens/admin-roles/README.md) (desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Access tokens, none yet](screens/tokens/README.md) (desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Access tokens, listed](screens/tokens-list/README.md) (desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Record list](screens/records/README.md) (desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Long page](screens/long/README.md) (desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Change password, wrong current password](screens/account-err-current/README.md) (desktop-1280-light), [Change password, the two do not match](screens/account-err-mismatch/README.md) (desktop-1280-light), [Change password, saved (answer simulated)](screens/account-saved/README.md) (desktop-1280-light), [Account, linking single sign-on refused](screens/account-err-sso/README.md) (desktop-1280-light), [Account, single sign-on linked](screens/account-sso-linked/README.md) (desktop-1280-light), [Toast: user disabled, with Undo](screens/admin-users-toast-disabled/README.md) (desktop-1280-light), [Toast: after Undo](screens/admin-users-toast-undone/README.md) (desktop-1280-light), [Toast: user added (answer simulated)](screens/admin-users-toast-added/README.md) (desktop-1280-light), [Toast: single sign-on unlinked (answer simulated)](screens/admin-users-toast-unlinked/README.md) (desktop-1280-light), [Toast: password reset (answer simulated)](screens/admin-users-toast-password/README.md) (desktop-1280-light), [Disable refused: the last administrator](screens/admin-users-err-lockout/README.md) (desktop-1280-light), [Disable, the app cannot be reached](screens/admin-users-err-unreachable/README.md) (desktop-1280-light), [Add user page, the server fails: a toast (simulated)](screens/admin-users-add-page-err-failed/README.md) (desktop-1280-light), [After a token is revoked](screens/tokens-revoked/README.md) (desktop-1280-light), [Toast: record saved](screens/records-toast-saved/README.md) (desktop-1280-light)

### KIT-07

**The submit label of Change single sign-on overflows its button** · usability · kit · **fixed**

- **Seen:** At 390 px "Change single sign-on" touches both edges of a 175 px button. At 360 px it is cut on both sides. In the question before signing out with unsent changes, "Sign out and keep 2 changes on this device" is 344 px wide in a 384 px dialog and ends 52 px outside it, on a tablet and at 1280 px.
- **Why it matters:** The one action of the sheet looks broken, and part of its name is missing.
- **Fix:** One FormActions component for the footer of every form, in place of the copied grid class, and the same row inside AlertDialog.Footer: a wrapping row; each button flex 1 1 9.375rem, min-width fit-content, white-space normal. Tried in Chromium: two short labels stay side by side from 326 px up, a long one puts the buttons on two lines, and at 200 % text a label that is wider than the sheet wraps inside its button.
- **Code:** go/scaffold/templates/ui-sso/kit/ui/src/routes/(app)/admin/users/[id]/relink/+page.svelte.tmpl; ui/packages/tenant-kit-ui/src/lib/components/alert-dialog/alert-dialog-footer.svelte
- **Resolution:** Built as written.
- **Screens:** [Change single sign-on sheet](screens/admin-users-relink/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Change single sign-on sheet, refused](screens/admin-users-relink-err/README.md) (phone-390-light, phone-390-dark), [Sign out with unsent changes, from the More sheet](screens/offline-sign-out/README.md) (tablet-768-light, desktop-1280-light)

### KIT-08

**A person with no role can open New token but can never create one** · state · kit · **fixed**

- **Seen:** listTokens returns no grantable scope, so the sheet shows the label "Scopes" with nothing under it. Create token answers "Choose at least one scope".
- **Why it matters:** The form demands a choice that does not exist, and does not say why.
- **Fix:** Without a grantable scope the page has no "Create token" and its empty state says why: "No access tokens", "Your roles give no access that a token could carry. Ask an administrator for a role."
- **Code:** go/scaffold/templates/ui/kit/ui/src/routes/(app)/account/tokens/new/+page.svelte.tmpl
- **Resolution:** Built as written.
- **Screens:** [Access tokens, none yet](screens/tokens/README.md), [New access token sheet, a person with no role](screens/tokens-new-no-scopes/README.md)

### KIT-09

**The links of the error summary are 18 px high** · accessibility · kit · **fixed**

- **Seen:** "Enter a title" measures 71 by 18 px; two links sit 20 px apart. The minimum target is 44 px (COMPONENTS rule 1).
- **Why it matters:** On a phone the person taps the wrong field, at the moment something has already gone wrong.
- **Fix:** Each error is a block link of at least 44 px.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/form-error-summary/form-error-summary.svelte
- **Resolution:** Built as written.
- **Screens:** [Gallery: error summary](screens/gallery-error-summary/README.md), [Wide form, refused](screens/form-refused/README.md)

### KIT-42

**At 200 % text a long name pushes a dialog out of its own box** · accessibility · kit · **fixed**

- **Seen:** At 390 px and 200 % text the Unlink dialog is 326 px wide and its content 430 px: title, sentence and both buttons run past the edge of the box and of the screen. In the Change single sign-on sheet the name runs under the Close button and out of the panel, the title starts level with the drag handle, and its last line lies on the first line of the text below. "alexandra.montgomery" is one word to the browser.
- **Why it matters:** DESIGN 2: the layout MUST survive 200 % text, and names use overflow-wrap: anywhere. The person who needs large text cannot read what they are about to confirm.
- **Fix:** Titles and descriptions of Dialog, AlertDialog and Sheet wrap anywhere, the content grid has a zero minimum width, and the sheet header does not shrink (the panel squeezes it below its own content today).
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/alert-dialog/alert-dialog-content.svelte; ui/packages/tenant-kit-ui/src/lib/components/sheet/sheet-title.svelte; ui/packages/tenant-kit-ui/src/lib/components/sheet/sheet-header.svelte
- **Resolution:** Built as written.
- **Screens:** [Change single sign-on sheet](screens/admin-users-relink/README.md) (phone-390-text200), [Unlink single sign-on dialog](screens/admin-users-unlink/README.md) (phone-390-text200)

### KIT-52

**A failure of the device's storage is explained by a cause that is not true** · content · kit · **fixed**

- **Seen:** When the storage fails under an open screen, as on a full phone, the shell says "This app was updated in another tab. Reload to keep saving on this device." (offline-storage-lost). Every storage_unavailable that was not a refused session becomes "updated": a full disk, blocked storage, and also a sign-out in another tab, which deletes the database. After a real update (offline-storage-updated) that sentence is right, and the page adds a second alert with another cause: "Couldn't save. This device's storage is not available to this app."
- **Why it matters:** The person looks for another tab while the phone is full, and what they do next is not kept.
- **Fix:** OfflineError gets an optional `reason`, and lostBy takes it. "updated": the store was closed by a versionchange with a new version; "signed_out": by one without, which is a deleted database; "full": QuotaExceededError; "blocked": the rest, also a connection that the browser dropped. Sentences of the shell: updated as today; "You signed out in another tab. Reload to sign in."; "This phone has no room left for this app. Free some space, then reload."; "This device's storage is not available to this app." Each has Reload. The page always says the outcome beside its form, "Couldn't save.", at every try, because the shell's alert can be off the screen; it no longer says a cause. The sample page and the add-offline-screen skill show this, and that an entry which is too large gets its own sentence, because the shell does not speak for that one; a tenant's own pages keep their sentence until the tenant changes it. PATTERNS P15 gets these among the offline shell notices; the table of DESIGN 8.2 for (offline), an owner decision, is not touched.
- **Code:** ui/packages/tenant-kit-ui/src/lib/offline/errors.ts, store.ts:117,260; go/scaffold/templates/ui-offline/kit/ui/src/lib/offline/client.ts.tmpl, storage-lost.ts.tmpl; ui-offline/kit/ui/e2e/offline-unit.spec.ts.tmpl:83; ui-offline/tenant items/new/+page.svelte.tmpl:90; add-offline-screen/SKILL.md.tmpl:213; ui/design-system/PATTERNS.md P15
- **Resolution:** Built. The page says "Couldn’t save." at every try, and the shell gives the cause.
- **Screens:** [The device's storage fails while a screen is open](screens/offline-storage-lost/README.md), [The app was updated in another tab](screens/offline-storage-updated/README.md)

### KIT-57

**Update ready reloads the page in the middle of something** · state · kit · **fixed**

- **Seen:** applyUpdate reloads every time, and the sync sheet offers "Update ready" on any screen. Read in the code; the picture is of the sheet without an update. On trackstand a reload stops the recording of a ride until the person goes back to the ride and presses Resume, because a running activity lives in the page. Nothing says so before.
- **Why it matters:** One tap on a helpful button interrupts what the person is doing, and the time until they notice is lost.
- **Fix:** The offline library gets `hold(sentence)`, which returns a release: a screen calls it while something runs that a reload would end. While anything holds, the sheet does not offer the button and says the sentence of that hold, as deferSignIn takes one, because only the app can name what is running; without one it says "An update is ready. You can apply it when you are done here." P15 gets the row. A hold covers its own tab: only the tab that asked reloads. A new build that raises the version of the store still closes the store of the other tabs, which KIT-52 explains with its cause. The Reload of a storage failure stays, since nothing can be saved then.
- **Code:** go/scaffold/templates/ui-offline/kit/ui/src/lib/offline/client.ts.tmpl:207, SyncHost.svelte.tmpl, routes/(offline)/offline/sync/+page.svelte.tmpl; ui/packages/tenant-kit-ui/src/lib/patterns/SyncSheet.svelte; ui/design-system/PATTERNS.md P15
- **Resolution:** Built. The page reloads within 3 seconds, only after a tap, and nothing typed is lost.
- **Screens:** [Sync sheet with a waiting change, offline](screens/offline-sync/README.md)

### KIT-58

**A screen that needs the whole window cannot ask for it** · layout · kit · **fixed**

- **Seen:** On a phone in landscape, 844 by 390, the side navigation takes 225 px and the header row and title 150 px. What is left shows one row and a half of a ride's figures; Pause and Finish start 454 px down. AppShell has no way to leave its frame out, and a tenant that swaps the shell loses the state of the page.
- **Why it matters:** A phone on a handlebar, a stand or a counter is used in landscape, at a glance, and there the frame is most of the screen.
- **Fix:** AppShell takes `bare`: the side navigation, the tab bar and the header row are not drawn, the skip link, the toaster and the sheets stay. The three are siblings of main, so each gets its own condition and the page is not mounted again when `bare` changes; main also drops the space it keeps free for the tab bar. DESIGN 2 gets the exception under Frame, and says when: only while one timed activity runs, and the screen then shows its own way out and the sync status itself. The default stays.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/app-shell/app-shell.svelte; ui/design-system/DESIGN.md 2, COMPONENTS.md 10
- **Resolution:** Built. With `bare`, the More list for pages without JavaScript stays.
- **Screens:** [A ride on a phone in landscape](screens/offline-whole-window/README.md) (landscape-844-light)

### KIT-61

**A second tap on Save sends the form again** · state · kit · **fixed**

- **Seen:** While a save runs, the button stays enabled and has no aria-busy. Tried with an answer held back by 1.5 s: two taps sent two requests from the record sheet (savedAs) and two from New access token. On glpbuddy, whose helper comes from the add-screen skill, two taps stored two doses. DESIGN 8.2 and COMPONENTS 1 already ask for a busy state until the server answers.
- **Why it matters:** A phone on a slow line gives no sign, the person taps again, and the record is there twice.
- **Fix:** savedAs cancels a submit while the same form waits for an answer, and marks the button that sent it with aria-busy and aria-disabled, its label unchanged. aria-disabled and not disabled: Button draws both the same, the guard already stops the second request, and the focus stays where it is. COMPONENTS 1 says: aria-busy, with aria-disabled where the submit is guarded (savedAs, once), otherwise disabled, as the sign-in and the password forms do. The guard ends with the answer, and also when the submit is cancelled or aborted, because SvelteKit does not call back then. It is exported as `once(submit)` for a helper that does not use savedAs. A page with a submit of its own around savedAs (New access token, Add user) wraps that submit in `once`, because savedAs sees an answer only if the page passes it on; the inner guard recognises the same submission by its controller and does not stop it. The add-screen skill gives out a savedInSheet without a guard, which glpbuddy copied: it uses `once`. A double tap without JavaScript, a reload that posts again and an answer that never arrives are not solved by it: there the API must know a repeated request. No request message changes for that; the kit has two ways. `replay` with rpc.ReplayTx (v1.5.0) does all of it, and keeps every answer for 90 days. `own_idempotency_key` (v1.5.1) only passes the Idempotency-Key header on to the method: the tenant stores the key and a hash of what was sent with the entry, under a unique index per person, and looks it up (commsgun has this, per app); no second copy of the entry exists. In both ways a repeat with the same content gets the stored entry, and the same key with other content is refused with "This was already saved, with the values from before your change. You can change it in the list.", a new row of DESIGN 8.2; answered with the old entry, a correction would be lost under "Saved". The add-screen skill says so, and how a form carries the key: a hidden field made with the page. A form with typed values keeps its key until its save is stored, also when the data of the page loads again; a button that adds something at once keeps it only until the page has loaded again and shows what is stored, or a second press that is meant would be dropped. After a stored save there is a new key at once. The key is checked against a pattern and a length, because the kit passes it on unread. One more try with the same key when the API answers Aborted (two presses at the same moment on Postgres). What the person is told when no answer arrives is KIT-67. errors.ts gives idempotency_key_reused the sentence of DESIGN 8.2 (today "That is not possible for this account") and tells Aborted apart; the action tries once more.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/drawer.ts:245 (savedAs); go/scaffold/templates/ui*/kit/ui/src/routes/(app)/account/tokens/new, admin/users/new; go/scaffold/templates/base/kit/.agents/skills/add-screen/SKILL.md.tmpl:221; ui/design-system/COMPONENTS.md 1; ui/packages/tenant-kit-server/src/errors.ts
- **Resolution:** Built. The button stays busy until the answer; a list’s own pages open in the package’s own `DrawerHost`.
- **Screens:** [New access token sheet](screens/tokens-new/README.md) (phone-390-light), [Record list, Edit sheet](screens/records-edit/README.md) (phone-390-light), [A record sheet while its save is on its way](screens/form-saving/README.md)

### KIT-64

**A failed save in a long sheet is told out of sight** · state · kit · **fixed**

- **Seen:** FormSheet draws "Couldn't save." above the form and neither scrolls nor moves. Tried with the connection dropped: in the record sheet on a phone in landscape the message ends 265 px above the visible part (the picture); in glpbuddy's Log dose, 1,537 px in a sheet of 775 px, it is 649 px above. Focus stays on Save. The message also pushes the form down by 76 px: on a phone in portrait Save goes from 768 px to 801 px and is cut by the edge of the screen.
- **Why it matters:** The person sees a button that does nothing and presses it again, or leaves believing that it was saved.
- **Fix:** The alert sticks to the top of what scrolls: in the sheet at a negative `top` as large as the sheet's own padding, or the form shows in a gap of 10 px above it; in FormFrame as a page (KIT-38) at 0. Its background is opaque. Save stays under the finger as the retry: FormSheet and FormFrame measure the pressed button before and after the alert appears and scroll by the difference, with the browser's own scroll anchoring off for that moment (Safari has none, Chrome would correct twice). Focus does not move. While the alert stands, the scroller gets a scroll-padding of its height, so that a focused field is never under it. It goes at the next `submit` event of the form, which FormSheet listens to itself. PATTERNS P1 says so. A refusal is not touched: there the focus goes to the first refused field, or to the summary when no field was refused (KIT-50).
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/FormSheet.svelte, FormFrame.svelte; ui/design-system/PATTERNS.md P1
- **Resolution:** Built as written.
- **Screens:** [A record sheet after a failed save, seen from the Save button](screens/form-failed-long/README.md) (landscape-844-light)

### KIT-67

**A save whose answer was lost is told as not saved** · state · kit · **fixed**

- **Seen:** The server stored the change and the connection dropped before its answer arrived. The sheet says "Couldn't save. Something went wrong on our side and this wasn't saved. Try again in a moment." Tried with a new access token here, a bottle on happybabytracker and a dose on glpbuddy: all were stored, and a second Save stored a second dose. The time limit of the API does it too: with the API held still for 5 s after the request had reached it, the form said "The service is not responding, try again soon", and the token was stored.
- **Why it matters:** The person does what the app says and saves again. Then there are two tokens, two bottles, or two doses.
- **Fix:** One more outcome, in the words "No answer. We can't tell whether it worked. Check before you try again.", for a save and for Disable or Revoke alike. saveFailure also returns which outcome it is, so that a form whose second try does no harm (a setting, a delete) can say so instead: there is nothing to check. saveFailure (KIT-66) uses it only where it is true. It reads `result.status`, or else the status that the error carries: a request of the browser that failed (500 without a status of its own) is "no answer", or "no connection" when the device was offline as the button was pressed, a value that every caller reads at that moment; 502 and 504 are "no answer"; 503 keeps "this wasn't saved". On the server only DeadlineExceeded changes: errors.ts answers 504 with this sentence, which a form that returns fail(status, message) then shows by itself, with or without JavaScript. The session check keeps 503 for its own time limit, because the action has not run. The error page and the add-screen skill treat 504 like 503, and Sign in says for both what KIT-11 has where nothing was being saved. Accepted: a call that breaks because the API was stopped keeps 503, although it may have been stored in the milliseconds between the commit and the answer. After every "No answer", a refusal with status 504 included, the list must show what is stored. One principle: a lost answer loads what a stored one would have loaded, and never replaces a typed value. The caller decides whether to load, and the package has one function for it, loadAgain(). That one knows two things by itself, both by registration: it waits for an open FormSheet, and does nothing on a page in FormFrame. It is called for the page under a FormSheet when that sheet closes and a save in it got no answer, whatever its alert says by then; and by an action whose success refreshes the page it stands on (Disable, Enable, roles, Revoke, Sign out of a device). It is not called by a form that is open as a page, because its success would have left the page; nor by a form whose fields are drawn from the page's data, because a second Save sets the same values, unless that Save would be refused without the load, as with a version (trackstand TS-12). loadAgain calls refreshAll (invalidateAll, which the generated pages and the skill use today, resets page.state and so closes an open sheet), waits while a FormSheet is open, as registerSheet knows it (Roles, More and dialogs do not count), and is dropped when the person goes to another page. It does nothing on a page in FormFrame, which registers itself (KIT-38), so that an Undo tapped there does not replace what is typed. A sheet or a form page that holds a list of its own gives its own load, loadAgain(load): that one neither waits for the sheet nor is skipped, keeps what is typed itself, and still starts only after the question below. A load of a sheet's own is dropped when that sheet closes, or it would open the sheet again over the next one; the page under it loads then, as after any save without an answer. The caller does not await it: busy ends with the answer. Undo and savedAs with after: "stay" load through it too, also after an answer: today they load at once, and what was typed in an open sheet can be lost (happybabytracker HB-86). An action that loads shows its "no answer" itself, a refusal with status 504 included, and does not put it into page.form, because the load clears that. (A page's form prop stays.) A toast never waits for a load: UsersScreen takes the outcome from its callbacks (onDisable and onEnable may return a promise of it) and not from the changed list. An Undo without an answer offers no "Try again" (KIT-38): the Undo of a delete adds the entry anew, and a second one would add it twice. Any of these loads starts only when GET /api/session (KIT-66) has answered 200, because a load without a connection would put an error page in its place; without that the question is asked again after 5 s, at the `online` event and when the page becomes visible. A 401 ends the asking. A failure with status 500 or more is drawn without the summary's title "Check the fields with a message." (KIT-50). New access token adds: "If the token is in the list, revoke it and create another.", since its text was in the lost answer. Change password has nothing to check, so it adds: "If your current password is refused next time, the new one is already set." DESIGN 8.2 gets the row. A second Save that stores twice is KIT-61. Tests: drop the answer after the server stored it; refuse the connection; hold the API past its limit. UsersScreen's part is in ui/packages/tenant-kit-ui/src/lib/screens/UsersScreen.svelte:204.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/drawer.ts:259 to 262; ui/packages/tenant-kit-server/src/errors.ts:15, README.md:57, tests/errors.test.ts:13, auth.ts (currentUser); go/scaffold/templates/ui/kit/ui/src/routes/login/+page.server.ts.tmpl:47, :75; go/scaffold/templates/base/kit/.agents/skills/add-screen/SKILL.md.tmpl:101; ui/design-system/DESIGN.md 8.2, 8.3; PATTERNS P6; the reload: go/scaffold/templates/ui/kit/ui/src/routes/(app)/admin/users/+page.svelte.tmpl (send), account/tokens/+page.svelte.tmpl, account/tokens/new/+page.svelte.tmpl
- **Resolution:** Built. Only a refusal by the API, or a connection that was never made, proves that nothing was stored; everything else is told as no answer.
- **Screens:** [The server stored the change and the answer was lost](screens/answer-lost/README.md)

### KIT-68

**Update ready can do nothing at all on a busy device** · state · kit · **fixed**

- **Seen:** Found while the first fixes of trackstand were tested, not in a picture. On a quiet machine 100 of 100 taps reloaded the page. With four busy processes beside it 5 of 25 did not: the tap arrived and the new worker was asked to take over, but it stayed "installed", the old one stayed "activated", and no controllerchange came within 30 s. A second tap changed nothing. A real phone was not tried.
- **Why it matters:** The button is the only way to a new version while a page is open, and it neither works nor says why. It is also why the generated test "a newer worker waits" fails now and then.
- **Fix:** The button goes busy with the tap, and the page always reloads: when the new worker takes over, or after a short limit without that. A page that still runs the old worker after it offers Update ready again and never reloads by itself. A hold (KIT-57) comes first: nothing reloads while something holds the page.
- **Code:** go/scaffold/templates/ui-offline/kit/ui/src/lib/offline/client.ts.tmpl:189-212 (watchUpdates, applyUpdate); go/scaffold/templates/ui-offline/kit/ui/src/service-worker/kit.ts.tmpl:44 (skipWaiting without waitUntil)
- **Resolution:** Built. The page reloads after 3 seconds even if the browser holds the new version back, and offers the update again.
- **Screens:** [Sync sheet with a waiting change, offline](screens/offline-sync/README.md)

## Minor

### KIT-10

**The error summary is worded and drawn unlike the design** · consistency · kit · **fixed**

- **Seen:** The design fixes "Check the fields with a message." and the alert look: 1.5 px --foreground border, foreground text. The component says "There is a problem" in red with a red border.
- **Why it matters:** Two alert styles for one meaning. Red marks destructive actions everywhere else.
- **Fix:** Default title "Check the fields with a message." and the Alert look; only the field messages stay --destructive.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/form-error-summary/form-error-summary.svelte
- **Resolution:** Built as written.
- **Screens:** [Gallery: error summary](screens/gallery-error-summary/README.md), [Wide form, refused](screens/form-refused/README.md)

### KIT-11

**Fixed sentences are not used, and one event has several** · content · kit · **fixed**

- **Seen:** Sign in refused: "The username or password is not right"; DESIGN 8.4 fixes "Incorrect username or password". Too many attempts: "try again later"; 8.2 fixes "try again in a minute". No connection: "The app cannot be reached, try again" on Sign in, Users and Access tokens; 8.2 has "No connection, so this wasn't saved. Try again when you're back online.", which sheets use. Server error: "Something went wrong, try again" against the fixed sentence. Passwords that differ: "The two new passwords do not match." (Account), "The passwords do not match" (sheets, fixed in PATTERNS P7), "The two passwords do not match." (the unused sheet of Users).
- **Why it matters:** The sentences are fixed so that a person meets one wording for one event in every tenant.
- **Fix:** The kit exports them once and the screens, the generated pages and errors.ts use them, telling offline from a server that fails as savedAs does. Where nothing was being saved (Sign in, Revoke, Disable): "No connection. Try again when you're back online." and "Something went wrong on our side. Try again in a moment." Adds these two to DESIGN 8.2.
- **Code:** ui/packages/tenant-kit-server/src/errors.ts:13; go/scaffold/templates/ui/kit/ui/src/routes/login/+page.server.ts.tmpl:74; ui/packages/tenant-kit-ui/src/lib/screens/AccountScreen.svelte:52
- **Resolution:** Built as written.
- **Screens:** [Sign in, wrong password](screens/login-refused/README.md), [Sign in, the app cannot be reached](screens/login-err-unreachable/README.md), [Sign in, too many attempts](screens/login-err-rate/README.md), [Change password, the two do not match](screens/account-err-mismatch/README.md), [Disable, the app cannot be reached](screens/admin-users-err-unreachable/README.md) (desktop-1280-light), [Revoke dialog, the app cannot be reached](screens/tokens-revoke-err/README.md)

### KIT-12

**Actions change their name between the button and the form** · content · kit · **fixed**

- **Seen:** "Add user" opens "Add user" and submits "Create user". "New token" opens "New access token" and submits "Create token". "Reset password" submits "Set password". DESIGN 9.2: an action keeps one name through the whole flow.
- **Why it matters:** The person checks twice that the button does what they came for.
- **Fix:** One name each. "Add user" opens "Add user" and submits "Add user". "Create token" opens "Create token" and submits "Create token". "Reset password" submits "Reset password" (SetPasswordForm takes the label). Listed in the release notes as deliberate renames. The default label of SetPasswordForm stays "Set password", which is right under "Set your password"; only the Reset password page passes its own.
- **Code:** go/scaffold/templates/ui-local/kit/ui/src/routes/(app)/admin/users/new/+page.svelte.tmpl; ui/packages/tenant-kit-ui/src/lib/patterns/SetPasswordForm.svelte
- **Resolution:** Built as written.
- **Screens:** [Add user sheet](screens/admin-users-add/README.md), [Add user, as a page](screens/admin-users-add-page/README.md), [Add user sheet, refused](screens/admin-users-add-refused/README.md), [Reset password sheet](screens/admin-users-password/README.md), [Access tokens, none yet](screens/tokens/README.md), [New access token sheet](screens/tokens-new/README.md), [New access token sheet, a person with no role](screens/tokens-new-no-scopes/README.md), [Access tokens, listed](screens/tokens-list/README.md), [Add user sheet, the username is taken](screens/admin-users-add-err-taken/README.md), [Add user sheet, the passwords differ](screens/admin-users-add-err-mismatch/README.md), [Add user sheet, the server fails (simulated)](screens/admin-users-add-err-failed/README.md), [Add user page, the server fails: a toast (simulated)](screens/admin-users-add-page-err-failed/README.md), [Reset password sheet, too short](screens/admin-users-password-err/README.md), [New access token sheet, refused](screens/tokens-new-err-blank/README.md), [The new token, shown once (answer simulated)](screens/tokens-created/README.md)

### KIT-13

**The sheet title and the Close button are not on one line** · visual · kit · **fixed**

- **Seen:** On a sheet with a one-line title and nothing under it the title is centred 52 px from the top edge and the Close icon 32 px. With a second line the step is 8 or 9 px.
- **Why it matters:** It reads as a mistake at the first thing the person looks at.
- **Fix:** Close is centred on the 48 px header block: level with a one-line title, and between the lines of a title with a second line.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/sheet/sheet-content.svelte
- **Resolution:** Built as written.
- **Screens:** [More sheet](screens/more-sheet/README.md), [Change theme sheet](screens/theme-sheet/README.md), [Add user sheet](screens/admin-users-add/README.md), [Add user sheet, refused](screens/admin-users-add-refused/README.md), [Roles sheet of a user](screens/admin-users-roles/README.md), [Reset password sheet](screens/admin-users-password/README.md), [Change single sign-on sheet](screens/admin-users-relink/README.md), [New access token sheet](screens/tokens-new/README.md), [New access token sheet, a person with no role](screens/tokens-new-no-scopes/README.md), [Record list, Edit sheet](screens/records-edit/README.md), [Sync sheet](screens/sync-sheet/README.md), [Role removal refused: the last administrator](screens/admin-users-err-roles/README.md), [Add user sheet, the username is taken](screens/admin-users-add-err-taken/README.md), [Add user sheet, the passwords differ](screens/admin-users-add-err-mismatch/README.md), [Add user sheet, the server fails (simulated)](screens/admin-users-add-err-failed/README.md), [Reset password sheet, too short](screens/admin-users-password-err/README.md), [Change single sign-on sheet, refused](screens/admin-users-relink-err/README.md), [New access token sheet, refused](screens/tokens-new-err-blank/README.md), [The new token, shown once (answer simulated)](screens/tokens-created/README.md)

### KIT-14

**A blank 48 px row sits above every title from 768 px up** · layout · kit · **fixed**

- **Seen:** The header row holds the app name on a phone. From 768 px the name moves to the side navigation but the empty row stays, so the first pixel of content is 64 px down.
- **Why it matters:** It pushes the content of every page down for nothing, and the title does not line up with the app name beside it.
- **Fix:** Draw the header row from 768 px only when it has something in it (a header or actions snippet).
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/app-shell/app-shell.svelte:158
- **Resolution:** Built as written.
- **Screens:** [Home, as generated](screens/home/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Account](screens/account/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Change theme sheet](screens/theme-sheet/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Users](screens/admin-users/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add user sheet](screens/admin-users-add/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add user, as a page](screens/admin-users-add-page/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Add user sheet, refused](screens/admin-users-add-refused/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Roles sheet of a user](screens/admin-users-roles/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Reset password sheet](screens/admin-users-password/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Change single sign-on sheet](screens/admin-users-relink/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Unlink single sign-on dialog](screens/admin-users-unlink/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Roles](screens/admin-roles/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Access tokens, none yet](screens/tokens/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [New access token sheet](screens/tokens-new/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [New access token sheet, a person with no role](screens/tokens-new-no-scopes/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Access tokens, listed](screens/tokens-list/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Revoke dialog](screens/tokens-revoke/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: buttons](screens/gallery-buttons/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: badges and alerts](screens/gallery-badges-and-alerts/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: cards](screens/gallery-cards/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: fields](screens/gallery-fields/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: choices](screens/gallery-choices/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: disclosure and progress](screens/gallery-disclosure-and-progress/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: table and headers](screens/gallery-table-and-headers/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: error summary](screens/gallery-error-summary/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: dialog](screens/gallery-dialog/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Gallery: toast with Undo](screens/gallery-toast/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Record list](screens/records/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Record list, Edit sheet](screens/records-edit/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Wide form](screens/form/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Wide form, refused](screens/form-refused/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Long page](screens/long/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Sync statuses](screens/sync-statuses/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Sync sheet](screens/sync-sheet/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light)

### KIT-15

**Page titles sit at different heights** · consistency · kit · **fixed**

- **Seen:** With an action the 30 px title is bottom-aligned to the 48 px button and starts 11 px lower than on a page without one. With a description the action drops to its own row on a phone, although it fits beside the title ("Items", "Add item").
- **Why it matters:** The title jumps as the person moves between pages.
- **Fix:** Title and action share a row, centred on each other; the description goes under both, over the full width. The action drops below only when the two do not fit on one line (Access tokens at 360 px).
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/page-header/page-header.svelte
- **Resolution:** Built as written.
- **Screens:** [Users](screens/admin-users/README.md), [Access tokens, none yet](screens/tokens/README.md), [Access tokens, listed](screens/tokens-list/README.md), [Record list](screens/records/README.md) (phone-390-light, phone-390-dark, phone-360-light)

### KIT-16

**The space under the page header is twice the rhythm** · layout · kit · **fixed**

- **Seen:** PageHeader pads 24 px below and the section gap adds 16 px, so 40 px separate a title from its content. Account has 40 px on one side of the hairline and 24 px on the other. DESIGN 2 sets 18 px between sections.
- **Why it matters:** A phone loses a row of content on every page.
- **Fix:** The header gives 18 px to what follows, once: screens add no gap of their own. With a rule: 18 px above it and 18 px below.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/page-header/page-header.svelte
- **Resolution:** Built as written.
- **Screens:** [Account](screens/account/README.md), [Users](screens/admin-users/README.md), [Roles](screens/admin-roles/README.md), [Access tokens, none yet](screens/tokens/README.md), [Access tokens, listed](screens/tokens-list/README.md)

### KIT-17

**A user with no role shows an empty cell** · content · kit · **fixed**

- **Seen:** Six of seven people have nothing under Roles. Active is repeated on every row.
- **Why it matters:** Blank can mean "none" or "not loaded". The badge that matters, Disabled, is the odd one out among identical pills.
- **Fix:** Say "No roles", and show a badge only for Disabled.
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/UsersScreen.svelte
- **Resolution:** Built as written.
- **Screens:** [Users](screens/admin-users/README.md)

### KIT-18

**Empty pages do not invite** · state · kit · **fixed**

- **Seen:** Access tokens says "No access tokens." in muted text and leaves the rest blank. The action is at the other end of the screen. The same holds for Users and Roles. DESIGN 6: one sentence and the action that fills it, in a dashed card (COMPONENTS 5).
- **Why it matters:** A person who has never made a token learns nothing about what one is.
- **Fix:** An EmptyState component (dashed card, 17/600 line, muted line, the action). Tokens, for a person who can make one: "No access tokens yet", "A token lets a script or another app sign in as you, with only the access you choose." and "Create token". For a person who cannot, KIT-08.
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/AccessTokensScreen.svelte
- **Resolution:** Built as written.
- **Screens:** [Access tokens, none yet](screens/tokens/README.md)

### KIT-19

**Roles nests cards inside a table, and the names do not line up** · visual · kit · **fixed**

- **Seen:** The role name sits against the top hairline while its card starts 8 px lower and its text 25 px lower. Each role costs a border in a border. At 320 px the table is 294 px in a 288 px region.
- **Why it matters:** The pairing of name and permissions takes a second look.
- **Fix:** One card with a row per role, as on Users (KIT-01): each row is a native disclosure whose summary is the name (15/600) with the count as a muted note, and the permissions are inside.
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/RolesScreen.svelte
- **Resolution:** Built. The rows of Roles start open.
- **Screens:** [Roles](screens/admin-roles/README.md)

### KIT-20

**Two styles of label for one kind of group** · consistency · kit · **fixed**

- **Seen:** In New access token "Scopes" is 13.5/600 in --foreground and "Expires after" is 13.5/400 in --muted-foreground. In Edit item, "Kind" is muted beside bold field labels.
- **Why it matters:** The weaker label reads as a note, not as the question.
- **Fix:** The Fieldset of KIT-35 draws every group's legend in the label style; RadioGroup uses it. ThemeSheet hides its legend, which repeats the title. Changes COMPONENTS section 3.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/radio-group/radio-group.svelte
- **Resolution:** Built as written.
- **Screens:** [Change theme sheet](screens/theme-sheet/README.md), [New access token sheet](screens/tokens-new/README.md), [New access token sheet, a person with no role](screens/tokens-new-no-scopes/README.md), [Gallery: choices](screens/gallery-choices/README.md), [Record list, Edit sheet](screens/records-edit/README.md), [New access token sheet, refused](screens/tokens-new-err-blank/README.md)

### KIT-21

**Reset password lays its buttons out unlike other sheets** · consistency · kit · **fixed**

- **Seen:** A 52 px "Set password" over a 56 px Cancel, both full width. Every other form sheet has two 56 px buttons side by side.
- **Why it matters:** Muscle memory for "primary left, Cancel right" fails here.
- **Fix:** SetPasswordForm takes the footer (submit label, cancel) and uses the shared FormActions.
- **Code:** go/scaffold/templates/ui-local/kit/ui/src/routes/(app)/admin/users/[id]/password/+page.svelte.tmpl
- **Resolution:** Built as written.
- **Screens:** [Reset password sheet](screens/admin-users-password/README.md), [Reset password sheet, too short](screens/admin-users-password-err/README.md)

### KIT-22

**Add user checks one field at a time** · state · kit · **fixed**

- **Seen:** Submitting the empty form marks only the password. The blank username is refused after the next try.
- **Why it matters:** Two rounds to learn what one could have said. DESIGN 4.3 asks for a message on every refused field.
- **Fix:** Check every field before sending, on the client and on the server; show every message and focus the first refused field, as PATTERNS P1 has it.
- **Code:** go/scaffold/templates/ui-local/kit/ui/src/routes/(app)/admin/users/new/+page.svelte.tmpl
- **Resolution:** Built as written.
- **Screens:** [Add user sheet, refused](screens/admin-users-add-refused/README.md)

### KIT-23

**The generated home page says the app name twice and offers nothing** · redundancy · kit · **fixed**

- **Seen:** The header reads "reports", the title reads "reports", the line under it "Signed in as morgan", which Account also says. Three generated tenants kept the line.
- **Why it matters:** It teaches the first screen a new tenant ships: identity instead of a task.
- **Fix:** The scaffold's home has the title "Home" and an EmptyState that names the file to edit. The signed-in line stays on Account only. The generated specs read the tenant's home today to prove a session ("Signed in as …" on /, and that sign-in ends on /), so no tenant can change its home. They prove it on /account instead, and hold when / redirects.
- **Code:** go/scaffold/templates/ui/tenant/ui/src/routes/(app)/+page.svelte.tmpl; go/scaffold/templates/ui/kit/ui/e2e/auth.spec.ts.tmpl:65, nojs.spec.ts.tmpl:45, ui-sso/kit/ui/e2e/sso.spec.ts.tmpl:45, ui-ldap/kit/ui/e2e/ldap.spec.ts.tmpl:8
- **Resolution:** Built as written.
- **Screens:** [Home, as generated](screens/home/README.md)

### KIT-24

**A phone tab bar with one tab** · usability · kit · **fixed**

- **Seen:** No entry of the generated layout or of nav.ts is primary, and the type of nav.ts does not allow it. The bar holds only More: 69 px of the screen for one centred button.
- **Why it matters:** Every page is two taps away and the bar looks empty.
- **Fix:** nav.ts starts with a Home entry, primary and with an icon, typed NavEntry[]. nav.ts belongs to the tenant, so existing tenants are not changed.
- **Code:** go/scaffold/templates/ui/tenant/ui/src/lib/nav.ts.tmpl
- **Resolution:** Built as written.
- **Screens:** [Home, as generated](screens/home/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Account](screens/account/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Users](screens/admin-users/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Add user, as a page](screens/admin-users-add-page/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Unlink single sign-on dialog](screens/admin-users-unlink/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Roles](screens/admin-roles/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Access tokens, none yet](screens/tokens/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Access tokens, listed](screens/tokens-list/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Revoke dialog](screens/tokens-revoke/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: buttons](screens/gallery-buttons/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: badges and alerts](screens/gallery-badges-and-alerts/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: cards](screens/gallery-cards/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: fields](screens/gallery-fields/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: choices](screens/gallery-choices/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: disclosure and progress](screens/gallery-disclosure-and-progress/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: table and headers](screens/gallery-table-and-headers/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: error summary](screens/gallery-error-summary/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: dialog](screens/gallery-dialog/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Gallery: toast with Undo](screens/gallery-toast/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Record list](screens/records/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Wide form](screens/form/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Wide form, refused](screens/form-refused/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Long page](screens/long/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Sync statuses](screens/sync-statuses/README.md) (phone-390-light, phone-390-dark, phone-360-light)

### KIT-25

**A tenant's own secondary pages come after user administration** · consistency · kit · **fixed**

- **Seen:** The generated layout lists Account, Access tokens, Users and Roles, then nav.ts. Entries marked primary come first, but every other page of the app is drawn under Roles. Read in the code (the reference tenant has no page of its own in the navigation); it shows in the tenants.
- **Why it matters:** The pages used daily are under the ones used once a year.
- **Fix:** Order: the tenant's entries, then Account, Access tokens, Users, Roles, then Change theme and Sign out. DESIGN 3.1 describes the present order without marking it as an owner decision, so the text changes with it. NavEntry gets an optional permission. The two generated layouts leave out an entry whose permission the person does not have, before they hand the entries to the slot, as DESIGN 3.1 asks: (app) takes the permissions from its server load, (offline) from the identity on the device.
- **Code:** go/scaffold/templates/ui/kit/ui/src/routes/(app)/+layout.svelte.tmpl; go/scaffold/templates/ui/kit/ui/src/routes/(app)/+layout.server.ts.tmpl, ui-offline/kit/ui/src/routes/(offline)/+layout.svelte.tmpl
- **Resolution:** Built as written.
- **Screens:** [Home, as generated](screens/home/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [More sheet](screens/more-sheet/README.md)

### KIT-26

**The sample record list is a table of things to act on** · consistency · kit · **fixed**

- **Seen:** COMPONENTS 15: a list of things to act on is rows in a card. The sample tenants read as the pattern uses Table. At 390 px the dates take three lines; at 360 px a name breaks inside a word ("Quarterl / y report"); at 320 px the table scrolls (309 px in 288).
- **Why it matters:** Tenants copy what the sample does, not what the text says.
- **Fix:** A RowList component (card, hairlines, title, detail, trailing action) and the sample drawn with it.
- **Code:** testdata/reference/overlay/ui/src/routes/(app)/reference/records/+page.svelte
- **Resolution:** Built as written.
- **Screens:** [Record list](screens/records/README.md), [Toast: record saved](screens/records-toast-saved/README.md)

### KIT-27

**The sync sheet can show the path of an API method** · content · kit · **fixed**

- **Seen:** A method with no display name is titled "/reference.v1.RecordsService/ArchiveRecord".
- **Why it matters:** PATTERNS P15 asks for the method's own name at worst. A person cannot decide about their own work from a path.
- **Fix:** Without a display name show the last part of the path as words: "Archive record". The path stays in Copy details. PATTERNS P15 already asks for the method's own name.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/SyncSheet.svelte
- **Resolution:** Built. A change without a name of its own shows its method in words, "Archive ride".
- **Screens:** [Sync sheet](screens/sync-sheet/README.md)

### KIT-28

**Two filled buttons in the sync sheet** · hierarchy · kit · **fixed**

- **Seen:** Try again and Done are both primary, 14 px apart. One per sheet is the rule (DESIGN 5).
- **Why it matters:** Nothing leads.
- **Fix:** Try again becomes outline.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/SyncSheet.svelte
- **Resolution:** Built as written.
- **Screens:** [Sync sheet](screens/sync-sheet/README.md)

### KIT-31

**The current tab is marked by colour alone, and the More tab never** · accessibility · kit · **fixed**

- **Seen:** The current tab is --primary text, the others --muted-foreground, and nothing else changes. In the grey palette that is black against grey. The More tab is always drawn muted, also when the page is one of its entries, such as Account or Users: then no tab is marked at all. This tenant has no tab but More; the marks of the others show in the tenants with tabs.
- **Why it matters:** Principle 2: colour is never the only signal.
- **Fix:** The icon of the current tab sits in a pill with the selected look of KIT-04 (56 by 28 px, --accent, 1 px --primary). More is marked in the same way when the current entry is in its sheet, and gets aria-current="true"; its name stays "More". Changes the current item of DESIGN 3.1 and the Tab bar row of COMPONENTS 10.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/app-shell/app-shell.svelte:187
- **Resolution:** Built as written.
- **Screens:** [Home, as generated](screens/home/README.md) (phone-390-light, phone-390-dark, phone-360-light), [Account](screens/account/README.md) (phone-390-light, phone-390-dark), [Users](screens/admin-users/README.md) (phone-390-light, phone-390-dark)

### KIT-34

**Several outcomes are not told, or not like the rest** · consistency · kit · **fixed**

- **Seen:** Revoke closes its dialog, the row is gone, and nothing is said. Change password puts "Your password has been changed." in the card. Add user, Reset password and Change single sign-on toast their result from a sheet, but opened as a page (a new tab, or no JavaScript) they go back to the list and say nothing (read in the code: savedAs returns before its toast, and the redirect carries no message). DESIGN 8.1 gives a toast to every write with no sheet open, PATTERNS P1 a message to the page after the redirect.
- **Why it matters:** Revoke cannot be undone, and after a password reset the list looks as before: the person cannot know whether it happened.
- **Fix:** Toasts "{name} revoked" and "Password changed". savedAs toasts after the redirect when it runs on a page. Without JavaScript (a post without the header x-sveltekit-action, which every enhanced post carries) the redirect says which save it was (?saved=added, a fixed list, never text from the address) and Users shows that sentence as it does for Unlink; a post with JavaScript gets the plain redirect, so nothing is said twice. Change password keeps its line in the page without JavaScript, and Access tokens gets one for Revoke, whose answer it ignores today. A sheet that cannot open because the request failed or the server answered 500 or more, keeps the page and says so in a toast with Try again, in the sentences of KIT-11: DrawerHost serves every link of the page and has no place beside one. Today it goes to the address, which shows an error page (glpbuddy GB-04). A redirect, a 403 and a 404 are still followed.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/drawer.ts (savedAs); ui/packages/tenant-kit-ui/src/lib/screens/UsersScreen.svelte, AccessTokensScreen.svelte, AccountScreen.svelte; go/scaffold/templates/ui*/kit/ui/src/routes/(app)/admin/users (page, new, [id]/password, [id]/relink), account/tokens; ui/packages/tenant-kit-ui/src/lib/patterns/DrawerHost.svelte:31
- **Resolution:** Built as written.
- **Screens:** [Change password, saved (answer simulated)](screens/account-saved/README.md), [After a token is revoked](screens/tokens-revoked/README.md)

### KIT-35

**A refusal that belongs to a field is shown at the top of the form** · content · kit · **fixed**

- **Seen:** "That name is already taken" (the field is called Username), "Choose at least one scope" and "Another user already signs in with that subject" stand in an alert at the top, with no field marked. "Choose at least one scope" stands 142 px above the group it is about.
- **Why it matters:** DESIGN 4.3 puts the message under its field. The person has to work out which one is meant.
- **Fix:** The three pages return the field with the message. "That username is already taken" under Username; the subject message under New subject; "Choose at least one scope" under the boxes of Scopes, in a new Fieldset component (legend, controls, hint and message, aria-describedby on the fieldset). An alert stays for what no field caused. A fieldset cannot take focus, so for Scopes the focus and the link of the summary go to its first checkbox. The package gets a NativeSelect in the same step, with the refused state of Input: COMPONENTS 2 leaves it to its first user, and all four tenants have styled one by hand, one of them without that state (happybabytracker HB-63).
- **Code:** go/scaffold/templates/ui-local/kit/ui/src/routes/(app)/admin/users/new/+page.server.ts.tmpl:62; tokens/new; relink
- **Resolution:** Built as written.
- **Screens:** [New access token sheet, a person with no role](screens/tokens-new-no-scopes/README.md), [Add user sheet, the username is taken](screens/admin-users-add-err-taken/README.md), [Change single sign-on sheet, refused](screens/admin-users-relink-err/README.md), [New access token sheet, refused](screens/tokens-new-err-blank/README.md)

### KIT-36

**Change password does not say the rule, and its refusal does not say which password is wrong** · content · kit · **fixed**

- **Seen:** The card has no "At least 16 characters" hint, which every other password form has. A wrong current password and a short new one both answer "The current password is wrong, or the new one is not allowed", with no field marked.
- **Why it matters:** The person has two fields to suspect and one rule nobody told them.
- **Fix:** Show the hint and check the length first with passwordProblem, as Reset password does. The refusal left is then the current password: "The current password is wrong", at that field. The hint goes while the field has the message that says the same (KIT-43).
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/AccountScreen.svelte; go/scaffold/templates/ui/kit/ui/src/routes/(app)/account/+page.server.ts.tmpl:76
- **Resolution:** Built. A new password over 1024 bytes is refused at its own field, "Use a shorter password".
- **Screens:** [Account](screens/account/README.md), [Change password, wrong current password](screens/account-err-current/README.md)

### KIT-37

**One thing has several names** · consistency · kit · **fixed**

- **Seen:** The second password field is "Confirm password" (Set password), "Repeat the password" (Add user) and "Repeat the new password" (Reset password, Account). The provider is "SSO" on Sign in and "single sign-on" everywhere else.
- **Why it matters:** A person learns a word on one screen and does not find it on the next.
- **Fix:** "Repeat the password" where there is one password, "Repeat the new password" where there is a current one. "Sign in with single sign-on" on the sign-in button.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/SetPasswordForm.svelte; ui/packages/tenant-kit-ui/src/lib/screens/LoginScreen.svelte:75
- **Resolution:** Built as written.
- **Screens:** [Sign in](screens/login/README.md), [Sign in, wrong password](screens/login-refused/README.md), [Account](screens/account/README.md), [Add user sheet](screens/admin-users-add/README.md), [Reset password sheet](screens/admin-users-password/README.md), [Set password](screens/set-password/README.md), [Sign in, the app cannot be reached](screens/login-err-unreachable/README.md), [Sign in, single sign-on needs linking first](screens/login-err-sso/README.md), [Sign in, too many attempts](screens/login-err-rate/README.md)

### KIT-38

**A failed save on a page is told in a toast that leaves** · state · kit · **fixed**

- **Seen:** Without a sheet, failedSave raises a plain toast: 6 s, role="status", no way to try again, while the form keeps its values and looks saved. PATTERNS P1 has "page re-renders with the Alert and the values".
- **Why it matters:** Look away for 6 seconds and the page looks saved: the form still shows the values.
- **Fix:** FormFrame, as a page, registers itself the way FormSheet does and shows the same alert above the form, "Couldn't save." and the reason; the submit button is the retry, and the alert goes at the next submit. That is what PATTERNS P1 has for the page. A failure that has a place on the page is said there (KIT-33 for Disable); only a failed Undo has none, and it moves to toast.failure, whose "Try again" posts the Undo again. DESIGN 4.3 gets that wording in place of "only when no sheet is open". When a sheet over such a page closes, the page is registered again: registerSheet holds one value today and lets it go with the sheet.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/drawer.ts:182; ui/packages/tenant-kit-ui/src/lib/patterns/drawer.ts (registerSheet)
- **Resolution:** Built as written.
- **Screens:** [Add user page, the server fails: a toast (simulated)](screens/admin-users-add-page-err-failed/README.md)

### KIT-39

**The filled button after creating a token is Done** · hierarchy · kit · **fixed**

- **Seen:** Copy the token is an outline button; Done, which closes the only view of the token, is filled and sits in the thumb's place.
- **Why it matters:** The eye and the thumb go to the button that closes the only view of the token. If it was not copied, the person has to revoke it and start again.
- **Fix:** Once the page runs, Copy the token is the filled button until it has been used (a copy that the browser refuses counts, because the token is then selected for copying by hand), then Done is. The server draws Done filled, since Copy needs JavaScript. Changes COMPONENTS 9 (Done is always the primary of a sheet footer) for a sheet that shows something once.
- **Code:** go/scaffold/templates/ui/kit/ui/src/routes/(app)/account/tokens/new/+page.svelte.tmpl:88
- **Resolution:** Built as written.
- **Screens:** [The new token, shown once (answer simulated)](screens/tokens-created/README.md)

### KIT-41

**Account offers to link single sign-on to someone who is linked** · state · kit · **fixed**

- **Seen:** After linking, the card says "Your account is linked to single sign-on." and, right under it, still explains linking and shows "Link single sign-on". On the next visit the message is gone and only the offer is left.
- **Why it matters:** The person cannot tell whether it worked, and links again.
- **Fix:** The card has two states. Linked: "This account is linked to single sign-on." and no button. Not linked: the text and the button. The page needs to know which: a new field sso_linked on the session answer (tenantkit.identity.v1.User, additive).
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/SsoSection.svelte; go/scaffold/templates/ui/kit/ui/src/routes/(app)/account/+page.server.ts.tmpl:47
- **Resolution:** Built. Whether an account is linked comes from the API only, never from the address.
- **Screens:** [Account, single sign-on linked](screens/account-sso-linked/README.md)

### KIT-43

**A field says its rule twice when it is broken** · consistency · kit · **fixed**

- **Seen:** "At least 16 characters" and, 25 px lower, "Use at least 16 characters". The same with "As YYYY-MM-DD" and "Enter a date as YYYY-MM-DD".
- **Why it matters:** The eye has to compare two lines to learn that they are one.
- **Fix:** The kit's password fields leave their hint out while the field has the message that says the same rule: in SetPasswordForm, in Add user, and in Change password once it has the hint of KIT-36. Field itself stays as it is, with both lines: elsewhere the hint says something that the message does not, such as a unit or a time zone (glpbuddy), and must stay while a person corrects the value. The date of the sample loses its hint with KIT-44.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/SetPasswordForm.svelte:63; go/scaffold/templates/ui-local/kit/ui/src/routes/(app)/admin/users/new/+page.svelte.tmpl:72
- **Resolution:** Built. The hint is left out only while the message says the same rule.
- **Screens:** [Add user sheet, refused](screens/admin-users-add-refused/README.md), [Wide form, refused](screens/form-refused/README.md), [Reset password sheet, too short](screens/admin-users-password-err/README.md)

### KIT-44

**The sample asks people to type a date in a code format** · usability · kit · **fixed**

- **Seen:** Starts, Ends and Due are text fields with the hint "As YYYY-MM-DD". COMPONENTS 2 gives a date an input of type date.
- **Why it matters:** No date keyboard or calendar on a phone, and a format nobody writes by hand. Tenants copy the sample.
- **Fix:** type="date" in the sample's two forms, with the refusal "Enter a date".
- **Code:** testdata/reference/overlay/ui/src/routes/(app)/reference/form/+page.svelte:58
- **Resolution:** Built as written.
- **Screens:** [Record list, Edit sheet](screens/records-edit/README.md), [Wide form](screens/form/README.md), [Wide form, refused](screens/form-refused/README.md)

### KIT-45

**Buttons change sides between dialogs and sheets** · consistency · kit · **fixed**

- **Seen:** From 640 px a dialog has Cancel left and Revoke right. A sheet has its action left and Cancel right at every width, and a dialog on a phone has the action first.
- **Why it matters:** The place learned for "do it" is "leave it" in the next box.
- **Fix:** The action first and Cancel second everywhere, in the source order too, as PATTERNS P2 lists them. The component puts the focus on Cancel when a destructive dialog opens; today it is on the dialog's box.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/alert-dialog/alert-dialog-footer.svelte:16; ui/packages/tenant-kit-ui/src/lib/components/dialog/dialog-footer.svelte:16
- **Resolution:** Built as written.
- **Screens:** [Unlink single sign-on dialog](screens/admin-users-unlink/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Revoke dialog](screens/tokens-revoke/README.md) (tablet-768-light, desktop-1280-light, desktop-1280-dark, desktop-1920-light), [Revoke dialog, the app cannot be reached](screens/tokens-revoke-err/README.md) (tablet-768-light, desktop-1280-light)

### KIT-46

**Words from the code on people's screens** · content · kit · **fixed**

- **Seen:** "The provider's subject for the person: their sso-sub" (Change single sign-on), "Roles are defined in code; this list is read-only." (Roles), scopes named "items.read" (tokens). DESIGN 9.3: name things by what the person knows.
- **Why it matters:** The administrator has to know how the kit is built to fill in a field.
- **Fix:** "The id your sign-in provider gives this person (its sso-sub claim)" keeps the term an administrator needs to look up. Roles: "Roles come with the app and cannot be changed here." Scopes keep their code, because a script needs it; a sentence beside it waits for KIT-32.
- **Code:** go/scaffold/templates/ui-sso/kit/ui/src/routes/(app)/admin/users/[id]/relink/+page.svelte.tmpl; ui/packages/tenant-kit-ui/src/lib/screens/RolesScreen.svelte
- **Resolution:** Built as written.
- **Screens:** [Change single sign-on sheet](screens/admin-users-relink/README.md), [Roles](screens/admin-roles/README.md), [New access token sheet](screens/tokens-new/README.md), [Change single sign-on sheet, refused](screens/admin-users-relink-err/README.md), [New access token sheet, refused](screens/tokens-new-err-blank/README.md)

### KIT-47

**A refusal kept in the sync sheet is shown as a code** · content · kit · **fixed**

- **Seen:** "This couldn't be saved to your account: title_taken (title)."
- **Why it matters:** The person has to decide whether to discard their own work from a string they cannot read.
- **Fix:** Let a tenant give a sentence for each refusal, as it gives display names for methods, and fall back to the code.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/SyncSheet.svelte
- **Resolution:** Decided by the owner on 2026-12-24 and built as written, for v1.8.0. A tenant exports its sentences as `refusals` in `lib/offline/collections.ts`, by the name of the refusal. The name and the field stay in Copy details, and DESIGN 8.2 says so.
- **Screens:** [Sync sheet](screens/sync-sheet/README.md)

### KIT-48

**Blank fields are refused by the browser's bubble, not by the page** · state · kit · **fixed**

- **Seen:** Sign in, Change password and Create token have required fields and no novalidate, so an empty submit shows the browser's own tooltip on one field, in the browser's language and type. DESIGN 4.3 asks for novalidate and the message under the field; 8.4 repeats it for Sign in. Read in the code: a capture cannot show the bubble. Add user does it right.
- **Why it matters:** The same mistake is answered in two ways in one app, and the bubble leaves after a few seconds.
- **Fix:** novalidate on the three forms, each blank field refused under itself ("Enter your username", "Enter your password", "Enter a name").
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/LoginScreen.svelte; ui/packages/tenant-kit-ui/src/lib/screens/AccountScreen.svelte; go/scaffold/templates/ui/kit/ui/src/routes/(app)/account/tokens/new/+page.svelte.tmpl
- **Resolution:** Built as written.
- **Screens:** [Sign in](screens/login/README.md), [Account](screens/account/README.md), [New access token sheet](screens/tokens-new/README.md)

### KIT-49

**Sign in clears the password when the connection was the problem** · state · kit · **fixed**

- **Seen:** With the app unreachable, or after too many attempts, the username stays and the password is gone. DESIGN 8.4 clears it after a wrong password; 8.2 keeps typed values when there is no connection.
- **Why it matters:** On a phone a 16-character password is typed again for nothing.
- **Fix:** LoginScreen takes keepPassword, which the generated page sets for every status but a wrong password.
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/LoginScreen.svelte; go/scaffold/templates/ui/kit/ui/src/routes/login/+page.svelte.tmpl
- **Resolution:** Built as written.
- **Screens:** [Sign in, the app cannot be reached](screens/login-err-unreachable/README.md), [Sign in, too many attempts](screens/login-err-rate/README.md)

### KIT-50

**Refused forms have no summary** · consistency · kit · **fixed**

- **Seen:** Add user, Reset password and Change password show the message under the field and nothing above the form. DESIGN 4.3 and PATTERNS P1 ask for "Check the fields with a message." above the fields; the kit has the component and only the samples use it.
- **Why it matters:** Without JavaScript the page comes back at its top, and nothing there says that the form was refused.
- **Fix:** FormErrorSummary above the fields of the kit's form pages and of Change password, with the wording and look of KIT-10. Focus goes to the first refused field (PATTERNS P1): the summary takes it only when none of its errors names a field, and role="alert" announces it either way. COMPONENTS 2 ("that takes focus") changes with it. The fields of these forms get an id, which the summary links to. A new refusal clears an older "Couldn't save" alert, in FormSheet and FormFrame. The summary itself moves the focus, to the first field that its errors name, so a form that uses it gets this without code of its own.
- **Code:** go/scaffold/templates/ui-local/kit/ui/src/routes/(app)/admin/users/new/+page.svelte.tmpl; ui/packages/tenant-kit-ui/src/lib/patterns/SetPasswordForm.svelte; ui/packages/tenant-kit-ui/src/lib/screens/AccountScreen.svelte; ui/packages/tenant-kit-ui/src/lib/components/form-error-summary/form-error-summary.svelte
- **Resolution:** Built as written.
- **Screens:** [Add user sheet, refused](screens/admin-users-add-refused/README.md), [Change password, the two do not match](screens/account-err-mismatch/README.md), [Add user sheet, the passwords differ](screens/admin-users-add-err-mismatch/README.md), [Reset password sheet, too short](screens/admin-users-password-err/README.md)

### KIT-53

**The sync status touches the page's own button** · layout · kit · **fixed**

- **Seen:** "Synced" ends at 64 px and the action of the page starts at 64 px, at the same right edge: two outline buttons that share a border. The quietest state of all has the look of an action.
- **Why it matters:** Two buttons that touch are pressed by mistake, and a status that says nothing competes with the page's action.
- **Fix:** 18 px under the header row, the space DESIGN 2 sets between blocks. While it says Synced the status is the ghost Button, 48 px high as before; it gets the border when something waits, was not accepted or needs a sign-in. COMPONENTS 19 says so.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/app-shell/app-shell.svelte:151; sync-status/SyncStatus.svelte; ui/design-system/COMPONENTS.md 19
- **Resolution:** Built as written.
- **Screens:** [Header of a page with an action, Synced](screens/offline-header/README.md)

### KIT-54

**The sync status leaves the page to open a sheet over nothing** · usability · kit · **fixed**

- **Seen:** Tapping the status goes to /offline/sync. Behind the sheet there is no page and no title, also when it was tapped in the middle of something. Done goes back in the history, and the page starts again.
- **Why it matters:** P15 says that the status opens the sheet. A look at what waits should not cost the place on the page.
- **Fix:** SyncHost, which already holds the outbox and the store, renders the SyncSheet and hands `open(note?)` out with `sync`. SyncStatus takes an optional `onopen`; a plain click calls it in place of the link to the sync page only. "Sign in to sync" stays a link to /login. The href stays for a new tab and a direct visit, where the page shows the same sheet over the app's shell. The sheet closes when the store is left. The starter Layout slot passes the new value on; a tenant that does not change its slot keeps the link. The kit's own test must hold for both slots, so it checks the sheet and no longer the address.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/sync-status/SyncStatus.svelte; go/scaffold/templates/ui-offline/kit/ui/src/lib/offline/SyncHost.svelte.tmpl, client.ts.tmpl (Sync); routes/(offline)/offline/sync/+page.svelte.tmpl; ui-offline/kit/ui/e2e/offline.spec.ts.tmpl:158,196; ui/tenant/ui/src/lib/slots/Layout.svelte.tmpl; ui/design-system/COMPONENTS.md 19
- **Resolution:** Built as written.
- **Screens:** [Sync sheet with a waiting change, offline](screens/offline-sync/README.md)

### KIT-55

**"Sign in to sync" moves the page down in the middle of something** · layout · kit · **fixed**

- **Seen:** When the session ends during a ride, the status becomes two lines of text and drops to a row of its own. The title and the figures move down by 47 px.
- **Why it matters:** deferSignIn exists for a screen that must not be disturbed, and it moves everything on it.
- **Fix:** With deferSignIn and `onopen` (KIT-54) the status keeps its size and place: a 48 px button with the icon and "Sign in to sync". It opens the sync sheet and hands it the sentence, which the sheet shows as its first line. The sheet has no link to sign in either: when the tenant stops passing deferSignIn, the status is the link to /login again. With deferSignIn and no `onopen` it stays as it is today, so that a tenant that does not change its slot keeps the sentence on the screen.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/sync-status/SyncStatus.svelte:41-49; patterns/SyncSheet.svelte; ui/design-system/COMPONENTS.md 19
- **Resolution:** Built as written.
- **Screens:** [Sign in to sync, while a ride is recorded](screens/offline-sign-in/README.md) (phone-390-light, phone-390-dark)

### KIT-56

**The offline pages are bare** · visual · kit · **fixed**

- **Seen:** "You are offline" is a title over three bold words that are links. "Sign in needs a connection" has one. Without JavaScript an offline screen is a line of unstyled text against the corner of the window. When the storage cannot be opened at all, the page is one alert and Reload, without a heading or a document title.
- **Why it matters:** These pages appear when something is already wrong, and they look broken themselves.
- **Fix:** The pages with JavaScript use ErrorScreen (KIT-03), which takes a list as well as one action and needs no server load. "You are offline": "These screens work without a connection.", then the entries as rows of 48 px with their icon and a chevron, in the list that is named "Available offline" today. "Sign in needs a connection": "Connect this device once to sign in.", then Try again. Storage that cannot be opened: "This screen can't open here", the sentence of KIT-52 for its reason (the one for blocked storage when there is none), and Reload. DESIGN 8.7 and P15 get this third title. The notice without JavaScript stays what the owner decided, one sentence and nothing else (DESIGN principle 4, P15): hooks.server.ts gives its paragraph the classes of the centred card. The titles stay as DESIGN 8.7 and P15 word them.
- **Code:** go/scaffold/templates/ui-offline/kit/ui/src/routes/offline/page/+page.svelte.tmpl; routes/(offline)/+layout.svelte.tmpl (no_identity, unavailable); go/scaffold/templates/ui/kit/ui/src/hooks.server.ts.tmpl:64
- **Resolution:** Built. "You are offline" keeps Try again under the rows.
- **Screens:** [You are offline](screens/offline-page/README.md), [Offline with no one signed in on this device](screens/offline-signed-out/README.md), [An offline screen without JavaScript](screens/offline-nojs/README.md), [The device's storage cannot be opened](screens/offline-storage-blocked/README.md)

### KIT-59

**The sync status counts parts, not things** · content · kit · **fixed**

- **Seen:** One refused ride is "6 not accepted" in the header and "Start ride, 6 changes" in the sheet, because a ride is sent in six parts. "The browser may remove unsent changes" stands above it without a word on what helps.
- **Why it matters:** The person looks for six problems and has one.
- **Fix:** One number means one row. The status, the question before signing out and the sheet count the rows that the sheet lists: changes that share a group, a state and a refusal are one. OutboxStatus gets three optional numbers for it (waitingRows, refusedRows, stuckRows, plain numbers so that an unchanged status is not published again), and SyncStatus falls back to the counts it has. The Badge "N changes" goes. Discard asks "Discard Start ride?" and says below "6 parts of it are removed from this phone and will not be sent.", which also holds when other parts were sent already; a row of one keeps the sentence of today. "The browser may remove unsent changes" gets "Open the app with a connection to send them." only while something is waiting, since a refused change is not sent by a connection. COMPONENTS 19 (N is the number of rows) and P15 (Group, Storage not persisted, Discard) change; none of the three is an owner decision.
- **Code:** ui/packages/tenant-kit-ui/src/lib/offline/outbox.ts:16,212,226; components/sync-status/SyncStatus.svelte; patterns/SyncSheet.svelte; go/scaffold/templates/ui-offline/kit/ui/src/lib/offline/sign-out.ts.tmpl; ui/design-system/PATTERNS.md P15
- **Resolution:** Built as written.
- **Screens:** [Sync sheet with a refused ride](screens/offline-sync-refused/README.md)

### KIT-60

**An installed app opened without a connection starts one tap away from its offline screen** · usability · kit · **fixed**

- **Seen:** The manifest starts at "/", which is not an offline screen. Without a connection the service worker answers it with "You are offline" and the links to the screens that work, also when the app exists for one of them. Read in the code; the page it ends on is pictured.
- **Why it matters:** The moment offline screens are for starts with a detour, for a person who opened the app for that one screen.
- **Fix:** lib/offline/app.ts, the tenant's file with the name on the device, may export `startUrl`; the manifest uses it and falls back to "/". The manifest also gets `id: "/"` in the same change: without one the start address is the identity of the app, and a new start address would make the browser see another app beside the installed one. The generated route imports the file as a namespace and reads it through a type with an optional startUrl, so that a tenant without the export still builds. The starter file has the export, commented. Whether an app that is installed already takes the new address up is up to the browser; nothing is promised for it.
- **Code:** go/scaffold/templates/ui-offline/kit/ui/src/routes/manifest.webmanifest/+server.ts.tmpl:12; ui-offline/tenant/ui/src/lib/offline/app.ts.tmpl; ui-offline/kit/ui/src/service-worker/kit.ts.tmpl:62
- **Resolution:** Built as written.
- **Screens:** [You are offline](screens/offline-page/README.md)

### KIT-63

**Every app builds its own list of signed-in devices, or has none** · redundancy · kit · **fixed**

- **Seen:** The kit's API lists a person's sessions and ends one. No screen of the kit shows them. glpbuddy and happybabytracker each built the list: one shows a bare date, so that three sessions of a day read the same, the other has the time and "Sign out all other devices". commsgun and trackstand have no list. On trackstand a session lasts 30 days from its last use, so a lost phone stays signed in until the password is changed; on commsgun it ends after 12 hours.
- **Why it matters:** The same screen twice, with different faults, and a security control that half the apps lack.
- **Fix:** A `DevicesSection` in the package, taken from happybabytracker, whose page spec fixes its words: the title "Signed-in devices"; "Each row is a device or browser where you’re signed in. Signing one out ends that session only."; a row per session with the device, the Badge "This device" with "Active now", or "Last active 3 hours ago" and Sign out; "Sign out all other devices", which opens a second step that names the number, says that this device stays signed in, and works without JavaScript; "No other devices are signed in."; the toasts "Signed out {device}" and "Signed out of all other devices". One line is added: the API moves last_seen_at only for a sliding session, so when it equals created_at the row says "Signed in 3 hours ago". When the list cannot be read the section says so and the rest of Account stays. A generated file exports it as an account section with its load and its two actions; the starter slots/account.ts lists it. An app adds one line; the two that have a list of their own replace it with that line, and for the others it stays their choice.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/ (new); go/scaffold/templates/ui/kit/ui/src/lib/devices-section.ts.tmpl (new); ui/tenant/ui/src/lib/slots/account.ts.tmpl; proto/tenantkit/identity/v1/session.proto:39,45
- **Resolution:** Built. "Each asks for your password the next time" is left out, because it is not true with single sign-on. An app that is upgraded adds `devicesSection` itself.
- **Screens:** [Signed-in devices, as one app built it](screens/devices-section/README.md), [Signed-in devices, as another app built it](screens/devices-page/README.md)

### KIT-65

**A refused form leaves its sheet when the sheet was opened with a query** · state · kit · **fixed**

- **Seen:** savedAs hands a refusal to SvelteKit's update(), which navigates when the address of the action is not the address in the bar, query included. Tried with Add user opened as /admin/users/new?team=2: the refusal closes the sheet and shows the form as a page. No link of the kit has a query; a link of a tenant may, such as "Log dose" for one medication. The helper in the add-screen skill has the same fault.
- **Why it matters:** The list under the sheet is lost, and Back leads somewhere else.
- **Fix:** While a sheet is open, savedAs and the helper of the skill apply a refusal with update({ reset: false, navigate: false }): it stays in the sheet, whatever the address is. A test opens a sheet with a query, gets a refusal and still finds the dialog.
- **Code:** ui/packages/tenant-kit-ui/src/lib/patterns/drawer.ts:263; go/scaffold/templates/base/kit/.agents/skills/add-screen/SKILL.md.tmpl:228
- **Resolution:** Built as written.
- **Screens:** [A refused Add user whose sheet was opened by a link with a query](screens/sheet-lost/README.md)

## Polish

### KIT-29

**Pressed and disabled states differ between controls of one family** · consistency · kit · **fixed**

- **Seen:** A pressed Toggle has no check; a pressed chip of a ToggleGroup has one, and COMPONENTS 4 gives it to both. A disabled Checkbox or Switch dims only the box and leaves its label at full strength; a disabled Radio row dims whole.
- **Why it matters:** The non-colour signal is missing on the single toggle.
- **Fix:** Toggle draws the check when pressed. A disabled Checkbox and Switch dim their label too.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/toggle/toggle.svelte
- **Resolution:** Built as written.
- **Screens:** [Gallery: choices](screens/gallery-choices/README.md)

### KIT-30

**Dialog and AlertDialog differ in padding, corner and text size** · consistency · kit · **fixed**

- **Seen:** Dialog: 24 px, --radius-xl, 14 px text. AlertDialog: 16 px, --radius-card-section, 15 px text.
- **Why it matters:** Two boxes with one job look like two products.
- **Fix:** Dialog takes AlertDialog's box.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/dialog/dialog-content.svelte
- **Resolution:** Built as written.
- **Screens:** [Gallery: dialog](screens/gallery-dialog/README.md)

### KIT-32

**Nothing says what a role allows where it is given** · content · kit · **fixed**

- **Seen:** The Roles sheet and Add user list "admin" and "member". The Roles page has only permission codes ("tenantkit_users:manage").
- **Why it matters:** The person grants access from memory.
- **Fix:** A role gets a description of one line in api/acl/roles.yaml, an additive field on tenantkit.identity.v1.Role, and it is shown under the name in the Roles sheet, in Add user and on the Roles page.
- **Code:** go/acl/roles.go; proto/tenantkit/identity/v1/admin.proto; ui/packages/tenant-kit-ui/src/lib/screens/UsersScreen.svelte
- **Resolution:** Decided by the owner on 2026-12-24 and built as written, for v1.8.0. The description is optional: a role without one shows its name alone, so a tenant writes it when it wants to.
- **Screens:** [Add user sheet](screens/admin-users-add/README.md), [Add user, as a page](screens/admin-users-add-page/README.md), [Add user sheet, refused](screens/admin-users-add-refused/README.md), [Roles sheet of a user](screens/admin-users-roles/README.md)

### KIT-40

**Toasts end with and without a full stop, and differ in height** · consistency · kit · **fixed**

- **Seen:** "jordan disabled." and "Single sign-on unlinked for robin." against "User added", "Password reset for riley" and "Item saved". With Undo a toast is 56 px high, without it 33 px: 14 px text with 6 px above and below.
- **Why it matters:** At 33 px the toast is the smallest box on the page and is easy to miss above the tab bar; the full stops make one component read as two.
- **Fix:** A toast of one phrase has no full stop; the fixed failure sentences keep theirs. One minimum height, 48 px. One toast at a time: the package exports a toast that clears the one before, which the kit's own code does by hand and two tenants forget.
- **Code:** ui/packages/tenant-kit-ui/src/lib/screens/UsersScreen.svelte; ui/packages/tenant-kit-ui/src/lib/components/toaster/toaster.svelte
- **Resolution:** Built as written.
- **Screens:** [Gallery: toast with Undo](screens/gallery-toast/README.md), [Toast: user disabled, with Undo](screens/admin-users-toast-disabled/README.md), [Toast: after Undo](screens/admin-users-toast-undone/README.md), [Toast: user added (answer simulated)](screens/admin-users-toast-added/README.md), [Toast: single sign-on unlinked (answer simulated)](screens/admin-users-toast-unlinked/README.md), [Toast: password reset (answer simulated)](screens/admin-users-toast-password/README.md), [Toast: record saved](screens/records-toast-saved/README.md)

### KIT-62

**From 768 px a toast is centred on the window, not on the page** · layout · kit · **fixed**

- **Seen:** At 768 px the toast runs from 206 to 562 px and lies across the border of the side navigation, which ends at 225 px. At 1280 px it is off the middle of the page's column.
- **Why it matters:** It looks misplaced, and on a tablet it covers the navigation.
- **Fix:** From 768 px the toaster is moved by half the width of the side navigation, to the middle of the main column. svelte-sonner fixes `left: 50%` above 600 px and ignores the offset there, so the shell sets it in CSS on the container. While a sheet or a dialog is open, with `bare` (KIT-58) and on a phone it stays in the middle of the window, where the sheet is. COMPONENTS 8 says so.
- **Code:** ui/packages/tenant-kit-ui/src/lib/components/toaster; app-shell/app-shell.svelte; ui/design-system/COMPONENTS.md 8
- **Resolution:** Built as written.
- **Screens:** [A toast from 768 px up](screens/toast-position/README.md)

## Screens

| Screen | Route | Screenshots | critical | major | minor | polish |
|---|---|---|---|---|---|---|
| [Home, as generated](screens/home/README.md) | `/` | 7 | 0 | 1 | 5 | 0 |
| [Sign in](screens/login/README.md) | `/login` | 7 | 0 | 0 | 2 | 0 |
| [Sign in, wrong password](screens/login-refused/README.md) | `/login` | 7 | 0 | 0 | 2 | 0 |
| [Unknown page, signed in](screens/not-found/README.md) | `/no-such-page` | 7 | 0 | 1 | 0 | 0 |
| [Account](screens/account/README.md) | `/account` | 7 | 0 | 3 | 7 | 0 |
| [More sheet](screens/more-sheet/README.md) | `/account` | 3 | 0 | 2 | 2 | 0 |
| [Change theme sheet](screens/theme-sheet/README.md) | `/account` | 7 | 0 | 1 | 3 | 0 |
| [Users](screens/admin-users/README.md) | `/admin/users` | 7 | 1 | 3 | 6 | 0 |
| [Add user sheet](screens/admin-users-add/README.md) | `/admin/users` | 7 | 0 | 1 | 4 | 1 |
| [Add user, as a page](screens/admin-users-add-page/README.md) | `/admin/users/new` | 7 | 0 | 3 | 3 | 1 |
| [Add user sheet, refused](screens/admin-users-add-refused/README.md) | `/admin/users` | 7 | 0 | 1 | 6 | 1 |
| [Roles sheet of a user](screens/admin-users-roles/README.md) | `/admin/users` | 7 | 0 | 1 | 2 | 1 |
| [Reset password sheet](screens/admin-users-password/README.md) | `/admin/users` | 7 | 0 | 1 | 5 | 0 |
| [Change single sign-on sheet](screens/admin-users-relink/README.md) | `/admin/users` | 8 | 0 | 3 | 3 | 0 |
| [Unlink single sign-on dialog](screens/admin-users-unlink/README.md) | `/admin/users` | 8 | 0 | 2 | 3 | 0 |
| [Roles](screens/admin-roles/README.md) | `/admin/roles` | 7 | 0 | 3 | 5 | 0 |
| [Access tokens, none yet](screens/tokens/README.md) | `/account/tokens` | 7 | 0 | 4 | 6 | 0 |
| [New access token sheet](screens/tokens-new/README.md) | `/account/tokens` | 7 | 0 | 2 | 6 | 0 |
| [New access token sheet, a person with no role](screens/tokens-new-no-scopes/README.md) | `/account/tokens` | 7 | 0 | 2 | 5 | 0 |
| [Access tokens, listed](screens/tokens-list/README.md) | `/account/tokens` | 7 | 1 | 3 | 5 | 0 |
| [Revoke dialog](screens/tokens-revoke/README.md) | `/account/tokens` | 7 | 1 | 1 | 3 | 0 |
| [Set password](screens/set-password/README.md) | `/reference/set-password` | 7 | 0 | 0 | 1 | 0 |
| [Gallery: buttons](screens/gallery-buttons/README.md) | `/reference/gallery?section=buttons` | 7 | 0 | 1 | 2 | 0 |
| [Gallery: badges and alerts](screens/gallery-badges-and-alerts/README.md) | `/reference/gallery?section=badges-and-alerts` | 7 | 0 | 1 | 2 | 0 |
| [Gallery: cards](screens/gallery-cards/README.md) | `/reference/gallery?section=cards` | 7 | 0 | 1 | 2 | 0 |
| [Gallery: fields](screens/gallery-fields/README.md) | `/reference/gallery?section=fields` | 7 | 0 | 1 | 2 | 0 |
| [Gallery: choices](screens/gallery-choices/README.md) | `/reference/gallery?section=choices` | 7 | 0 | 1 | 3 | 1 |
| [Gallery: disclosure and progress](screens/gallery-disclosure-and-progress/README.md) | `/reference/gallery?section=disclosure-and-progress` | 7 | 0 | 1 | 2 | 0 |
| [Gallery: table and headers](screens/gallery-table-and-headers/README.md) | `/reference/gallery?section=table-and-headers` | 7 | 0 | 1 | 2 | 0 |
| [Gallery: error summary](screens/gallery-error-summary/README.md) | `/reference/gallery?section=error-summary` | 7 | 0 | 2 | 3 | 0 |
| [Gallery: dialog](screens/gallery-dialog/README.md) | `/reference/gallery?section=overlays` | 7 | 0 | 1 | 2 | 1 |
| [Gallery: toast with Undo](screens/gallery-toast/README.md) | `/reference/gallery?section=overlays` | 7 | 0 | 1 | 2 | 1 |
| [Record list](screens/records/README.md) | `/reference/records` | 7 | 0 | 2 | 4 | 0 |
| [Record list, Edit sheet](screens/records-edit/README.md) | `/reference/records` | 7 | 0 | 2 | 4 | 0 |
| [Wide form](screens/form/README.md) | `/reference/form` | 7 | 0 | 1 | 3 | 0 |
| [Wide form, refused](screens/form-refused/README.md) | `/reference/form` | 7 | 0 | 2 | 5 | 0 |
| [Long page](screens/long/README.md) | `/reference/long` | 7 | 0 | 2 | 2 | 0 |
| [Sync statuses](screens/sync-statuses/README.md) | `/reference/sync?section=statuses` | 7 | 0 | 1 | 2 | 0 |
| [Sync sheet](screens/sync-sheet/README.md) | `/reference/sync?section=sheet` | 7 | 0 | 1 | 5 | 0 |
| [Sign in, the app cannot be reached](screens/login-err-unreachable/README.md) | `/login` | 4 | 0 | 0 | 3 | 0 |
| [Sign in, single sign-on needs linking first](screens/login-err-sso/README.md) | `/login?sso=link_required` | 4 | 0 | 0 | 1 | 0 |
| [Sign in, too many attempts](screens/login-err-rate/README.md) | `/login` | 4 | 0 | 0 | 3 | 0 |
| [A page while the API is unreachable](screens/error-api-down/README.md) | `/account` | 4 | 0 | 1 | 0 | 0 |
| [Users, opened by a person without that permission](screens/error-no-access/README.md) | `/admin/users` | 4 | 0 | 1 | 0 | 0 |
| [Change password, wrong current password](screens/account-err-current/README.md) | `/account` | 4 | 0 | 3 | 1 | 0 |
| [Change password, the two do not match](screens/account-err-mismatch/README.md) | `/account` | 4 | 0 | 3 | 2 | 0 |
| [Change password, saved (answer simulated)](screens/account-saved/README.md) | `/account` | 4 | 0 | 3 | 1 | 0 |
| [Account, linking single sign-on refused](screens/account-err-sso/README.md) | `/account?sso=already_linked` | 4 | 0 | 3 | 0 | 0 |
| [Account, single sign-on linked](screens/account-sso-linked/README.md) | `/account?sso=linked` | 4 | 0 | 3 | 1 | 0 |
| [Toast: user disabled, with Undo](screens/admin-users-toast-disabled/README.md) | `/admin/users` | 4 | 1 | 3 | 0 | 1 |
| [Toast: after Undo](screens/admin-users-toast-undone/README.md) | `/admin/users` | 4 | 1 | 3 | 0 | 1 |
| [Toast: user added (answer simulated)](screens/admin-users-toast-added/README.md) | `/admin/users` | 4 | 1 | 3 | 0 | 1 |
| [Toast: single sign-on unlinked (answer simulated)](screens/admin-users-toast-unlinked/README.md) | `/admin/users` | 4 | 1 | 3 | 0 | 1 |
| [Toast: password reset (answer simulated)](screens/admin-users-toast-password/README.md) | `/admin/users` | 4 | 1 | 3 | 0 | 1 |
| [Disable refused: the last administrator](screens/admin-users-err-lockout/README.md) | `/admin/users` | 4 | 2 | 3 | 0 | 0 |
| [Role removal refused: the last administrator](screens/admin-users-err-roles/README.md) | `/admin/users` | 4 | 1 | 2 | 1 | 0 |
| [Disable, the app cannot be reached](screens/admin-users-err-unreachable/README.md) | `/admin/users` | 4 | 2 | 3 | 1 | 0 |
| [Add user sheet, the username is taken](screens/admin-users-add-err-taken/README.md) | `/admin/users` | 4 | 0 | 2 | 3 | 0 |
| [Add user sheet, the passwords differ](screens/admin-users-add-err-mismatch/README.md) | `/admin/users` | 4 | 0 | 2 | 3 | 0 |
| [Add user sheet, the server fails (simulated)](screens/admin-users-add-err-failed/README.md) | `/admin/users` | 4 | 0 | 2 | 2 | 0 |
| [Add user page, the server fails: a toast (simulated)](screens/admin-users-add-page-err-failed/README.md) | `/admin/users/new` | 4 | 0 | 3 | 2 | 0 |
| [Reset password sheet, too short](screens/admin-users-password-err/README.md) | `/admin/users` | 4 | 0 | 2 | 5 | 0 |
| [Change single sign-on sheet, refused](screens/admin-users-relink-err/README.md) | `/admin/users` | 4 | 0 | 3 | 3 | 0 |
| [New access token sheet, refused](screens/tokens-new-err-blank/README.md) | `/account/tokens` | 4 | 0 | 2 | 5 | 0 |
| [The new token, shown once (answer simulated)](screens/tokens-created/README.md) | `/account/tokens` | 4 | 0 | 2 | 3 | 0 |
| [Revoke dialog, the app cannot be reached](screens/tokens-revoke-err/README.md) | `/account/tokens` | 4 | 1 | 2 | 2 | 0 |
| [After a token is revoked](screens/tokens-revoked/README.md) | `/account/tokens` | 4 | 1 | 3 | 1 | 0 |
| [Toast: record saved](screens/records-toast-saved/README.md) | `/reference/records` | 4 | 0 | 2 | 1 | 1 |
| [Gallery: failure toast](screens/gallery-toast-failure/README.md) | `/reference/gallery?section=overlays` | 4 | 0 | 0 | 0 | 0 |
| [Sign out with unsent changes, from the More sheet](screens/offline-sign-out/README.md) | `/ (trackstand /ride)` | 4 | 1 | 1 | 0 | 0 |
| [The device's storage fails while a screen is open](screens/offline-storage-lost/README.md) | `/ (trackstand /ride)` | 3 | 0 | 1 | 0 | 0 |
| [The app was updated in another tab](screens/offline-storage-updated/README.md) | `/ (trackstand /ride)` | 4 | 0 | 1 | 0 | 0 |
| [Header of a page with an action, Synced](screens/offline-header/README.md) | `/ (trackstand /rides)` | 4 | 0 | 0 | 1 | 0 |
| [Sync sheet with a waiting change, offline](screens/offline-sync/README.md) | `/offline/sync` | 4 | 0 | 2 | 1 | 0 |
| [Sign in to sync, while a ride is recorded](screens/offline-sign-in/README.md) | `/ (trackstand /ride)` | 3 | 0 | 0 | 1 | 0 |
| [You are offline](screens/offline-page/README.md) | `/offline/page` | 4 | 0 | 0 | 2 | 0 |
| [Offline with no one signed in on this device](screens/offline-signed-out/README.md) | `/ (trackstand /ride)` | 4 | 0 | 0 | 1 | 0 |
| [An offline screen without JavaScript](screens/offline-nojs/README.md) | `/ (trackstand /ride)` | 4 | 0 | 0 | 1 | 0 |
| [The device's storage cannot be opened](screens/offline-storage-blocked/README.md) | `/ (trackstand /ride)` | 4 | 0 | 0 | 1 | 0 |
| [Sync sheet with a refused ride](screens/offline-sync-refused/README.md) | `/offline/sync` | 4 | 0 | 0 | 1 | 0 |
| [A ride on a phone in landscape](screens/offline-whole-window/README.md) | `/ (trackstand /ride)` | 2 | 0 | 1 | 0 | 0 |
| [A toast from 768 px up](screens/toast-position/README.md) | `/ (glpbuddy /)` | 2 | 0 | 0 | 0 | 1 |
| [A record sheet while its save is on its way](screens/form-saving/README.md) | `/reference/records` | 4 | 0 | 1 | 0 | 0 |
| [Signed-in devices, as one app built it](screens/devices-section/README.md) | `/account (glpbuddy)` | 2 | 0 | 0 | 1 | 0 |
| [Signed-in devices, as another app built it](screens/devices-page/README.md) | `/account/sessions (happybabytracker)` | 2 | 0 | 0 | 1 | 0 |
| [A record sheet after a failed save, seen from the Save button](screens/form-failed-long/README.md) | `/reference/records` | 3 | 0 | 1 | 0 | 0 |
| [A refused Add user whose sheet was opened by a link with a query](screens/sheet-lost/README.md) | `/admin/users/new` | 2 | 0 | 0 | 1 | 0 |
| [After signing in again: a save that never happened is announced](screens/session-ended/README.md) | `/reference/records` | 4 | 1 | 0 | 0 | 0 |
| [The server stored the change and the answer was lost](screens/answer-lost/README.md) | `/reference/records` | 5 | 0 | 1 | 0 | 0 |
