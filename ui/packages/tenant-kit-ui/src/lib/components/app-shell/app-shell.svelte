<script lang="ts">
	import { DropdownMenu } from 'bits-ui';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import LogOutIcon from '@lucide/svelte/icons/log-out';
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import { buttonVariants } from '../button/index.js';
	import { PAGE_BLOCK } from '../page/block.js';
	import { Toaster } from '../toaster/index.js';
	import { toastOffset } from '../toaster/toast.js';
	import DrawerHost from '../../patterns/DrawerHost.svelte';
	import ThemeSheet from '../../patterns/ThemeSheet.svelte';
	import type { DrawerRoutes } from '../../patterns/drawer.js';
	import { getTheme, type Theme } from '../../theme.js';
	import { cn } from '../../utils.js';
	import MoreSheet from './MoreSheet.svelte';
	import NavMark from './NavMark.svelte';
	import { ACTION_ICON, MORE_ICON } from './icons.js';
	import { hasNavGroups, navGroups, navKey, navModel, type NavEntry, type NavItem } from './nav.js';

	let {
		appName,
		homeHref = '/',
		user = null,
		nav,
		actions,
		onSignOut,
		entries,
		header,
		drawer,
		theme,
		signOutAction = '/logout',
		bare = false,
		children
	}: {
		appName: string;
		homeHref?: string;
		/** The signed-in user; null hides the user menu. Without `entries` only. */
		user?: { username: string } | null;
		/** The header's links. Without `entries` only. */
		nav?: Snippet;
		/** Controls at the right of the header row. */
		actions?: Snippet;
		/** Called on Sign out instead of posting the sign-out form; Sign out is busy until what it returns has settled. */
		onSignOut?: () => void | Promise<void>;
		/** The design system's shell: tabs and a More sheet below 768 px, a side nav from 768 px. */
		entries?: NavEntry[];
		/** The left of the header row, for the app's own control; the app name by default. */
		header?: Snippet;
		/** The pages a `data-drawer` link opens in a sheet. */
		drawer?: DrawerRoutes;
		/** The stored theme, which More shows beside Change theme until the page reads it. */
		theme?: Theme;
		/** Where the Sign out form posts. */
		signOutAction?: string;
		/** With `entries`: no side nav, tab bar or header row, while one timed activity runs (DESIGN 2). */
		bare?: boolean;
		children: Snippet;
	} = $props();

	const model = $derived(navModel(entries ?? [], page.url.pathname));
	const inMore = $derived(model.more.some((item) => item.current));
	const grouped = $derived(hasNavGroups(model.side));
	const sideRuns = $derived(navGroups(model.side));
	const uid = $props.id();
	let moreOpen = $state(false);
	let themeOpen = $state(false);
	let tabBar = $state(0);
	// 0 from 768 px, where the bar is hidden.
	const offset = $derived(toastOffset(bare ? 0 : tabBar));
	let chosen = $state<Theme | null>(null);
	// Light, Dark or Auto.
	const themeNote = $derived.by(() => {
		const t = chosen ?? theme ?? 'auto';
		return t[0].toUpperCase() + t.slice(1);
	});

	// A sheet closes when the page changes under it.
	$effect(() => {
		void page.url.pathname;
		moreOpen = themeOpen = false;
	});
	// The note follows the stored choice: read on load and whenever the theme sheet closes.
	$effect(() => {
		if (!themeOpen) chosen = getTheme();
	});

	function openTheme() {
		moreOpen = false;
		themeOpen = true;
	}

	let signingOut = $state(false);
	async function signOut(e: MouseEvent) {
		if (!onSignOut) return;
		e.preventDefault();
		if (signingOut) return;
		signingOut = true;
		try {
			await onSignOut();
		} finally {
			signingOut = false;
		}
	}

	// The current entry's border takes its pixel from the padding, so nothing in the row moves.
	const SIDE_ENTRY =
		'flex min-h-11 w-full shrink-0 items-center gap-2.5 rounded-(--radius-compact) px-2.5 text-left text-(length:--font-size-secondary) font-semibold hover:bg-accent aria-[current=page]:border aria-[current=page]:border-primary aria-[current=page]:bg-accent aria-[current=page]:px-[calc(--spacing(2.5)-1px)] aria-[current=page]:text-accent-foreground';
	// A tab grows to its name. The share of the window is a last resort for 200 % text below 390 px: three names and
	// More then fit 320 px.
	const TAB =
		'flex min-h-13 flex-col items-center justify-center gap-0.5 px-0.5 text-[length:min(var(--font-size-meta-sm),6.2vw)] font-semibold';
	// From 768 px a toast stands over the main column, half the side nav to the right; a sheet or a dialog stands in the
	// middle of the window, and so does a toast over it. Important: svelte-sonner's own `left` is not in a layer.
	const TOAST_COLUMN =
		'md:[:root:not(:has([role=dialog][data-state=open],[role=alertdialog][data-state=open]))_&]:left-[calc(50%+--spacing(28.125))]!';
	// A group's name: 12.5/600 and muted, in line with the entries' icons.
	const GROUP_NAME =
		'px-2.5 pt-2.5 pb-1 text-(length:--font-size-meta) font-semibold wrap-anywhere text-muted-foreground';
	const tabColour = (current: boolean) => (current ? 'text-primary' : 'text-muted-foreground');
</script>

<a
	href="#main"
	class="sr-only rounded-lg bg-background px-3 py-2 text-foreground focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50"
>
	Skip to content
</a>
{#if entries}
	{#snippet sideEntry(item: NavItem, apart = false)}
		{#snippet content()}
			<NavMark
				icon={item.kind === 'link' ? item.icon : ACTION_ICON[item.kind]}
				class="size-4.5"
			/><span class="min-w-0 wrap-anywhere">{item.label}</span>
		{/snippet}
		{#if item.kind === 'link'}
			<a
				data-entry
				href={item.href}
				aria-current={item.current ? 'page' : undefined}
				class={cn(SIDE_ENTRY, apart && 'mt-2.5')}
			>
				{@render content()}
			</a>
		{:else if item.kind === 'theme'}
			<button data-entry type="button" class={SIDE_ENTRY} onclick={() => (themeOpen = true)}>
				{@render content()}
			</button>
		{:else}
			<form method="POST" action={signOutAction} class="contents">
				<button
					data-entry
					type="submit"
					class={cn(SIDE_ENTRY, 'aria-disabled:opacity-50')}
					aria-busy={signingOut}
					aria-disabled={signingOut}
					onclick={signOut}
				>
					{@render content()}
				</button>
			</form>
		{/if}
	{/snippet}

	{#snippet tabIcon(icon: NavEntry['icon'], current: boolean)}
		<span
			data-tab-icon
			class={cn(
				'grid h-7 w-full max-w-14 place-items-center rounded-full',
				current && 'border border-primary bg-accent'
			)}
		>
			<NavMark {icon} class="size-5.5" />
		</span>
	{/snippet}

	<div
		data-slot="app-shell"
		class="flex min-h-dvh flex-col bg-background text-foreground md:flex-row"
	>
		{#if !bare}
			<nav
				aria-label="Primary"
				class="sticky top-0 hidden h-dvh w-56.25 shrink-0 flex-col gap-1 overflow-y-auto border-r bg-card px-3 py-5 md:flex"
			>
				<a
					href={homeHref}
					class="flex min-h-11 min-w-0 shrink-0 items-center px-2.5 pb-3.5 text-base font-bold wrap-anywhere"
				>
					{appName}
				</a>
				{#if grouped}
					{#each sideRuns as run, i (i)}
						{#if run.actions}<hr class="my-1.5 border-border" />{/if}
						{#if run.label}
							<div
								role="group"
								aria-labelledby="{uid}-group-{i}"
								class="flex shrink-0 flex-col gap-1"
							>
								<p id="{uid}-group-{i}" data-nav-group class={GROUP_NAME}>{run.label}</p>
								{#each run.items as item (navKey(item))}
									{@render sideEntry(item)}
								{/each}
							</div>
						{:else}
							{#each run.items as item, j (navKey(item))}
								<!-- As far from the group before it as a group's name is. -->
								{@render sideEntry(item, j === 0 && !!sideRuns[i - 1]?.label)}
							{/each}
						{/if}
					{/each}
				{:else}
					{#each model.tabs as item (navKey(item))}
						{@render sideEntry(item)}
					{/each}
					{#if model.tabs.length > 0}<hr class="my-1.5 border-border" />{/if}
					{#each model.more as item (navKey(item))}
						{@render sideEntry(item)}
					{/each}
				{/if}
			</nav>
		{/if}

		<main
			id="main"
			tabindex="-1"
			class={cn(
				'min-w-0 flex-1 px-4 pt-4 outline-none',
				bare
					? 'pb-[calc(1rem+env(safe-area-inset-bottom))]'
					: 'pb-[calc(6rem+env(safe-area-inset-bottom))] md:pb-7'
			)}
		>
			{#if !bare}
				<!-- From 768 px the app name stands in the side nav, so the row is drawn only with something in it. From
				     1280 px it has the edges of the page's block (DESIGN §2.1), of a workspace too (§2.2). -->
				<header
					data-slot="app-shell-header"
					class={cn(
						PAGE_BLOCK,
						'xl:[main:has([data-slot=page][data-width=fluid])_&]:w-full',
						'mb-4.5 flex min-h-12 flex-wrap items-center gap-2',
						!header && !actions && 'md:hidden'
					)}
				>
					{#if header}
						{@render header()}
					{:else}
						<a
							href={homeHref}
							class="flex min-h-11 min-w-0 items-center text-base font-bold wrap-anywhere md:hidden"
						>
							{appName}
						</a>
					{/if}
					{#if actions}<div class="ml-auto flex min-w-0 items-center gap-2">
							{@render actions()}
						</div>{/if}
				</header>
			{/if}
			{@render children()}
			<noscript>
				<nav aria-label="More" class="mt-6 grid gap-1 border-t pt-4 md:hidden">
					{#each model.more as item (navKey(item))}
						{#if item.kind === 'link'}
							<a href={item.href} class="flex min-h-11 items-center font-semibold">{item.label}</a>
						{:else if item.kind === 'signout'}
							<form method="POST" action={signOutAction}>
								<button type="submit" class="min-h-11 font-semibold">{item.label}</button>
							</form>
						{/if}
					{/each}
				</nav>
			</noscript>
		</main>

		{#if !bare}
			<nav
				bind:offsetHeight={tabBar}
				aria-label="Primary"
				class="fixed inset-x-0 bottom-0 z-10 grid auto-cols-[minmax(min-content,1fr)] grid-flow-col border-t bg-card px-1.5 pt-1.5 pb-[calc(10px+env(safe-area-inset-bottom))] md:hidden"
			>
				{#each model.tabs as item (item.href)}
					<a
						href={item.href}
						aria-current={item.current ? 'page' : undefined}
						class={cn(TAB, tabColour(item.current))}
					>
						{@render tabIcon(item.icon, item.current)}{item.label}
					</a>
				{/each}
				<button
					type="button"
					aria-haspopup="dialog"
					aria-current={inMore ? 'true' : undefined}
					class={cn(TAB, tabColour(inMore))}
					onclick={() => (moreOpen = true)}
				>
					{@render tabIcon(MORE_ICON, inMore)}More
				</button>
			</nav>
		{/if}
	</div>

	<MoreSheet
		bind:open={moreOpen}
		items={model.more}
		{themeNote}
		{signOutAction}
		{signingOut}
		ontheme={openTheme}
		onsignout={signOut}
	/>
	<ThemeSheet bind:open={themeOpen} />
	{#if drawer}<DrawerHost routes={drawer} />{/if}
	<Toaster {offset} mobileOffset={offset} class={cn('toaster group', !bare && TOAST_COLUMN)} />
{:else}
	<div data-slot="app-shell" class="flex min-h-screen flex-col bg-background text-foreground">
		<header class="flex flex-wrap items-center gap-2 border-b px-4 py-2">
			<a href={homeHref} class="mr-4 text-base font-heading">{appName}</a>
			{#if nav}
				<nav aria-label="Main" class="flex flex-wrap items-center gap-1">{@render nav()}</nav>
			{/if}
			<div class="ml-auto flex items-center gap-1">
				{#if actions}{@render actions()}{/if}
				{#if user}
					<DropdownMenu.Root>
						<DropdownMenu.Trigger class={buttonVariants({ variant: 'ghost' })}>
							<span class="sr-only">Account menu for</span>
							{user.username}
							<ChevronDownIcon aria-hidden="true" />
						</DropdownMenu.Trigger>
						<DropdownMenu.Portal>
							<DropdownMenu.Content
								align="end"
								sideOffset={4}
								class="z-50 min-w-48 rounded-lg border bg-popover p-1 text-sm text-popover-foreground"
							>
								<DropdownMenu.Item
									class="flex min-h-11 cursor-default items-center gap-2 rounded-md px-3 -outline-offset-2 select-none data-highlighted:bg-accent data-highlighted:text-accent-foreground"
									onSelect={() => onSignOut?.()}
								>
									<LogOutIcon aria-hidden="true" class="size-4" />
									Sign out
								</DropdownMenu.Item>
							</DropdownMenu.Content>
						</DropdownMenu.Portal>
					</DropdownMenu.Root>
				{/if}
			</div>
		</header>
		<main id="main" tabindex="-1" class="mx-auto w-full max-w-5xl flex-1 px-4 py-6 outline-none">
			{@render children()}
		</main>
	</div>
{/if}
