# Add user page, the server fails: a toast (simulated)

`/admin/users/new` · admin · kit-owned screen

[All findings of homelab-tenant-kit](../../README.md)

**What works:** The values stay on the page.

**Verdict:** The toast is the only word on the failure, and leaves after 6 s.

## Findings on this screen

| Severity | Finding | Status |
|---|---|---|
| major | [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation | fixed |
| major | [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes | fixed |
| major | [KIT-06](../../README.md#kit-06) Kit pages do not follow the two-column decision or the 720 px cap | fixed |
| minor | [KIT-12](../../README.md#kit-12) Actions change their name between the button and the form | fixed |
| minor | [KIT-38](../../README.md#kit-38) A failed save on a page is told in a toast that leaves | fixed |

## Screenshots

### phone-390-light

- **minor:** [KIT-12](../../README.md#kit-12) Actions change their name between the button and the form; [KIT-38](../../README.md#kit-38) A failed save on a page is told in a toast that leaves

<img src="before/phone-390-light.webp" width="260" alt="Add user page, the server fails: a toast (simulated), phone-390-light">

### phone-390-dark

- **minor:** [KIT-12](../../README.md#kit-12) Actions change their name between the button and the form; [KIT-38](../../README.md#kit-38) A failed save on a page is told in a toast that leaves

<img src="before/phone-390-dark.webp" width="260" alt="Add user page, the server fails: a toast (simulated), phone-390-dark">

### tablet-768-light

- **major:** [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation; [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes
- **minor:** [KIT-12](../../README.md#kit-12) Actions change their name between the button and the form; [KIT-38](../../README.md#kit-38) A failed save on a page is told in a toast that leaves

<img src="before/tablet-768-light.webp" width="720" alt="Add user page, the server fails: a toast (simulated), tablet-768-light">

### desktop-1280-light

- **major:** [KIT-04](../../README.md#kit-04) The current page is not marked in the navigation; [KIT-05](../../README.md#kit-05) Most navigation entries have no icon and leave a hole where it goes; [KIT-06](../../README.md#kit-06) Kit pages do not follow the two-column decision or the 720 px cap
- **minor:** [KIT-12](../../README.md#kit-12) Actions change their name between the button and the form; [KIT-38](../../README.md#kit-38) A failed save on a page is told in a toast that leaves

<img src="before/desktop-1280-light.webp" width="720" alt="Add user page, the server fails: a toast (simulated), desktop-1280-light">
