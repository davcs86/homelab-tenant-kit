# Toast: user disabled, with Undo

`/admin/users` · admin · kit-owned screen

[All findings of homelab-tenant-kit](../../README.md)

**What works:** It names the person, offers Undo, and clears the tab bar.

**Verdict:** Good toast; the row it changed is hard to find.

## Findings on this screen

| Severity | Finding | Status |
|---|---|---|
| critical | [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are | fixed |
| major | [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation | fixed |
| major | [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes | fixed |
| major | [KIT-06](../../README.md#kit-06) Kit pages do not follow the two-column decision or the 720 px cap | fixed |
| polish | [KIT-40](../../README.md#kit-40) Toasts end with and without a full stop, and differ in height | fixed |

## Screenshots

### phone-390-light

- **critical:** [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are
- **polish:** [KIT-40](../../README.md#kit-40) Toasts end with and without a full stop, and differ in height

<img src="before/phone-390-light.webp" width="260" alt="Toast: user disabled, with Undo, phone-390-light">

### phone-390-dark

- **critical:** [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are
- **polish:** [KIT-40](../../README.md#kit-40) Toasts end with and without a full stop, and differ in height

<img src="before/phone-390-dark.webp" width="260" alt="Toast: user disabled, with Undo, phone-390-dark">

### tablet-768-light

- **critical:** [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are
- **major:** [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation; [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes
- **polish:** [KIT-40](../../README.md#kit-40) Toasts end with and without a full stop, and differ in height

<img src="before/tablet-768-light.webp" width="720" alt="Toast: user disabled, with Undo, tablet-768-light">

### desktop-1280-light

- **critical:** [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are
- **major:** [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation; [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes; [KIT-06](../../README.md#kit-06) Kit pages do not follow the two-column decision or the 720 px cap
- **polish:** [KIT-40](../../README.md#kit-40) Toasts end with and without a full stop, and differ in height

<img src="before/desktop-1280-light.webp" width="720" alt="Toast: user disabled, with Undo, desktop-1280-light">
