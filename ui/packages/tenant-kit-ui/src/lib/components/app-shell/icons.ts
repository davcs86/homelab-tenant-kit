import EllipsisIcon from '@lucide/svelte/icons/ellipsis';
import LogOutIcon from '@lucide/svelte/icons/log-out';
import SunMoonIcon from '@lucide/svelte/icons/sun-moon';

/** The icons of the shell's own entries. */
export const ACTION_ICON = { theme: SunMoonIcon, signout: LogOutIcon } as const;
export const MORE_ICON = EllipsisIcon;
