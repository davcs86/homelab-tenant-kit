import { getContext, setContext } from 'svelte';

const KEY = Symbol('tenant-kit-ui menu');

/** The trigger of a Menu.Root: the open list takes its name, and stands where it stands. */
export type MenuContext = { trigger: HTMLElement | null };

export const provideMenu = (menu: MenuContext): MenuContext => setContext(KEY, menu);
export const useMenu = (): MenuContext | undefined => getContext<MenuContext | undefined>(KEY);
