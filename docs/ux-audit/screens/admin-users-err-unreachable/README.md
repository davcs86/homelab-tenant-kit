# Disable, the app cannot be reached

`/admin/users` · admin · kit-owned screen

[All findings of homelab-tenant-kit](../../README.md)

**What works:** Nothing claims to have changed.

**Verdict:** On a phone and a tablet the person never sees the message.

## Findings on this screen

| Severity | Finding | Status |
|---|---|---|
| critical | [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are | fixed |
| critical | [KIT-33](../../README.md#kit-33) A refused Disable is silent when the list is scrolled | fixed |
| major | [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation | fixed |
| major | [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes | fixed |
| major | [KIT-06](../../README.md#kit-06) Kit pages do not follow the two-column decision or the 720 px cap | fixed |
| minor | [KIT-11](../../README.md#kit-11) Fixed sentences are not used, and one event has several | fixed |

## Screenshots

### phone-390-light

- **critical:** [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are; [KIT-33](../../README.md#kit-33) A refused Disable is silent when the list is scrolled

<img src="before/phone-390-light.webp" width="260" alt="Disable, the app cannot be reached, phone-390-light">

### phone-390-dark

- **critical:** [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are; [KIT-33](../../README.md#kit-33) A refused Disable is silent when the list is scrolled

<img src="before/phone-390-dark.webp" width="260" alt="Disable, the app cannot be reached, phone-390-dark">

### tablet-768-light

- **critical:** [KIT-01](../../README.md#kit-01) On a phone the actions of a user are off screen, and scrolling to them hides whose they are; [KIT-33](../../README.md#kit-33) A refused Disable is silent when the list is scrolled
- **major:** [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation; [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes

<img src="before/tablet-768-light.webp" width="720" alt="Disable, the app cannot be reached, tablet-768-light">

### desktop-1280-light

- **major:** [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation; [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes; [KIT-06](../../README.md#kit-06) Kit pages do not follow the two-column decision or the 720 px cap
- **minor:** [KIT-11](../../README.md#kit-11) Fixed sentences are not used, and one event has several

<img src="before/desktop-1280-light.webp" width="720" alt="Disable, the app cannot be reached, desktop-1280-light">
