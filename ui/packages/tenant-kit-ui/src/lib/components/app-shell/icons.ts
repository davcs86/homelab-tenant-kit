import EllipsisIcon from '@lucide/svelte/icons/ellipsis';
import HouseIcon from '@lucide/svelte/icons/house';
import KeyRoundIcon from '@lucide/svelte/icons/key-round';
import LogOutIcon from '@lucide/svelte/icons/log-out';
import ShieldCheckIcon from '@lucide/svelte/icons/shield-check';
import SunMoonIcon from '@lucide/svelte/icons/sun-moon';
import UserRoundIcon from '@lucide/svelte/icons/user-round';
import UsersIcon from '@lucide/svelte/icons/users';

/** The icons of the shell's own entries. */
export const ACTION_ICON = { theme: SunMoonIcon, signout: LogOutIcon } as const;
export const MORE_ICON = EllipsisIcon;

/** The icons of the kit's own entries and of Home, for a NavEntry's `icon`. */
export const navIcons = {
	home: HouseIcon,
	account: UserRoundIcon,
	tokens: KeyRoundIcon,
	users: UsersIcon,
	roles: ShieldCheckIcon
} as const;
