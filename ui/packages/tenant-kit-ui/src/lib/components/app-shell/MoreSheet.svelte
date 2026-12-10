<script lang="ts">
	import * as Sheet from '../sheet/index.js';
	import { navKey, type NavItem } from './nav.js';
	import { ACTION_ICON } from './icons.js';

	// The phone's More sheet: every entry that is not a tab, then Change theme and Sign out (COMPONENTS §9).
	let {
		open = $bindable(false),
		items,
		themeNote,
		signOutAction,
		ontheme,
		onsignout
	}: {
		open?: boolean;
		items: NavItem[];
		themeNote: string;
		signOutAction: string;
		ontheme: () => void;
		onsignout: (e: MouseEvent) => void;
	} = $props();

	const ROW =
		'flex min-h-14 w-full items-center gap-3 rounded-(--radius-control) px-3 text-left hover:bg-accent aria-[current=page]:text-primary';
</script>

{#snippet row(item: NavItem, note: string | undefined)}
	{@const Icon = item.kind === 'link' ? item.icon : ACTION_ICON[item.kind]}
	{#if Icon}<Icon aria-hidden="true" class="size-5 shrink-0" />{:else}<span
			aria-hidden="true"
			class="size-5 shrink-0"
		></span>{/if}
	<span data-label class="flex-1 font-semibold">{item.label}</span>
	{#if note}
		<span class="text-(length:--font-size-secondary-sm) text-muted-foreground">{note}</span>
	{/if}
{/snippet}

<Sheet.Root bind:open>
	<Sheet.Content>
		<Sheet.Header>
			<Sheet.Title>More</Sheet.Title>
			<Sheet.Description class="sr-only">Other pages and settings.</Sheet.Description>
		</Sheet.Header>
		<ul class="grid gap-1">
			{#each items as item (navKey(item))}
				<li>
					{#if item.kind === 'link'}
						<a href={item.href} aria-current={item.current ? 'page' : undefined} class={ROW}>
							{@render row(item, item.note)}
						</a>
					{:else if item.kind === 'theme'}
						<button type="button" class={ROW} onclick={ontheme}>
							{@render row(item, themeNote)}
						</button>
					{:else}
						<form method="POST" action={signOutAction}>
							<button type="submit" class={ROW} onclick={onsignout}>
								{@render row(item, item.note)}
							</button>
						</form>
					{/if}
				</li>
			{/each}
		</ul>
	</Sheet.Content>
</Sheet.Root>
