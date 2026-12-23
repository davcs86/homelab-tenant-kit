<script lang="ts">
	import {
		Button,
		DrawerHost,
		EmptyState,
		Page,
		PageHeader,
		RowList,
		drawerRoutes
	} from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../lib/app.js';

	// A record list (DESIGN §4.1): Add item and each Edit open their own pages in a FormSheet over this one, with
	// JavaScript; without it they are links to those pages. The shell opens only the kit's own pages in its sheet, so
	// this list has a DrawerHost with its own.
	let { data } = $props();

	const forms = drawerRoutes(
		import.meta.glob([
			'/src/routes/*/reference/records/new/+page.svelte',
			'/src/routes/*/reference/records/*/edit/+page.svelte'
		])
	);
	const dateFormat = new Intl.DateTimeFormat('en-US', { dateStyle: 'medium', timeZone: 'UTC' });
</script>

<svelte:head><title>Items · {appName}</title></svelte:head>

{#snippet addItem()}
	<Button href="/reference/records/new" data-drawer="Add item">Add item</Button>
{/snippet}

<Page.Root>
	<PageHeader
		title="Items"
		description="A record list whose forms open in sheets"
		actions={data.items.length > 0 ? addItem : undefined}
	/>
	<Page.Main>
		{#if data.items.length === 0}
			<EmptyState title="No items yet" description="An item you add shows here.">
				{@render addItem()}
			</EmptyState>
		{:else}
			<RowList.Root aria-label="Items">
				{#each data.items as item (item.id)}
					<RowList.Row title={item.name}>
						{#snippet detail()}
							<span>{item.kind}</span>
							<span>
								Due
								<time datetime={item.due}>
									{dateFormat.format(new Date(`${item.due}T00:00:00Z`))}
								</time>
							</span>
						{/snippet}
						<Button
							variant="outline"
							size="sm"
							href="/reference/records/{item.id}/edit"
							aria-label="Edit {item.name}"
							data-drawer="Edit {item.name}"
						>
							Edit
						</Button>
					</RowList.Row>
				{/each}
			</RowList.Root>
		{/if}
	</Page.Main>
</Page.Root>

<DrawerHost routes={forms} />
