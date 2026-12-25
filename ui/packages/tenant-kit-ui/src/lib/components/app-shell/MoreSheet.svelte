<script lang="ts">
	import { dropSecondTap } from '../alert-dialog/double-tap.js';
	import * as Sheet from '../sheet/index.js';
	import { cn } from '../../utils.js';
	import { hasNavGroups, navGroups, navKey, type NavGroup, type NavItem } from './nav.js';
	import { ACTION_ICON } from './icons.js';
	import NavMark from './NavMark.svelte';

	// The phone's More sheet: every entry that is not a tab, then Change theme and Sign out (COMPONENTS §9).
	let {
		open = $bindable(false),
		items,
		themeNote,
		signOutAction,
		signingOut,
		ontheme,
		onsignout
	}: {
		open?: boolean;
		items: NavItem[];
		themeNote: string;
		signOutAction: string;
		signingOut: boolean;
		ontheme: () => void;
		onsignout: (e: MouseEvent) => void;
	} = $props();

	const uid = $props.id();
	// Without groups it is one list, as before v1.8.
	const runs = $derived<NavGroup[]>(
		hasNavGroups(items) ? navGroups(items) : [{ actions: false, items }]
	);

	// The current row's border takes its pixel from the padding, so nothing in the row moves.
	const ROW =
		'flex min-h-14 w-full flex-wrap items-center gap-x-3 rounded-(--radius-control) px-[12px] py-2 text-left hover:bg-accent aria-[current=page]:border aria-[current=page]:border-primary aria-[current=page]:bg-accent aria-[current=page]:px-[11px] aria-[current=page]:text-accent-foreground';
</script>

{#snippet row(item: NavItem, note: string | undefined)}
	<NavMark icon={item.kind === 'link' ? item.icon : ACTION_ICON[item.kind]} class="size-5" />
	<!-- The words wrap as a radio row's do; the note goes under the label where it does not fit beside it. -->
	<span class="flex min-w-0 grow basis-[min-content] flex-wrap items-center gap-x-3">
		<span data-label class="min-w-0 grow basis-[min-content] font-semibold wrap-break-word">
			{item.label}
		</span>
		{#if note}
			<span class="text-(length:--font-size-secondary-sm) text-muted-foreground">{note}</span>
		{/if}
	</span>
{/snippet}

<Sheet.Root bind:open>
	<Sheet.Content>
		<Sheet.Header>
			<Sheet.Title>More</Sheet.Title>
			<Sheet.Description class="sr-only">Other pages and settings.</Sheet.Description>
		</Sheet.Header>
		<!-- The sheet comes up under the finger that opened it. -->
		<div class="grid grid-cols-[minmax(0,1fr)] gap-1" onclickcapture={dropSecondTap}>
			{#each runs as run, i (i)}
				{#if run.label}
					<p
						id="{uid}-group-{i}"
						data-nav-group
						class="px-3 pt-2.5 pb-1 text-(length:--font-size-meta) font-semibold wrap-anywhere text-muted-foreground"
					>
						{run.label}
					</p>
				{/if}
				<ul
					aria-labelledby={run.label ? `${uid}-group-${i}` : undefined}
					class={cn(
						'grid grid-cols-[minmax(0,1fr)] gap-1',
						!run.label && runs[i - 1]?.label && 'pt-2.5'
					)}
				>
					{#each run.items as item (navKey(item))}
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
									<button
										type="submit"
										class={cn(ROW, 'aria-disabled:opacity-50')}
										aria-busy={signingOut}
										aria-disabled={signingOut}
										onclick={onsignout}
									>
										{@render row(item, item.note)}
									</button>
								</form>
							{/if}
						</li>
					{/each}
				</ul>
			{/each}
		</div>
	</Sheet.Content>
</Sheet.Root>
