<script lang="ts">
	import { goto, preloadData } from '$app/navigation';
	import { page } from '$app/state';
	import { Button, EmptyState, FormSheet, Page, PageHeader, RowList } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../lib/app.js';
	import EditItem from './[id]/edit/+page.svelte';
	import NewItem from './new/+page.svelte';
	import { openRecord, type OpenRecord } from './sheet.js';

	// A record list (DESIGN §4.1): Add item and each Edit open their own pages in a FormSheet over this one, with
	// JavaScript; without it they are links to those pages. The kit's shell opens only the kit's own pages in its
	// sheet, so this page opens its own, in page.state.record.
	let { data } = $props();

	const open = $derived(openRecord());
	const dateFormat = new Intl.DateTimeFormat('en-US', { dateStyle: 'medium', timeZone: 'UTC' });

	async function inSheet(e: MouseEvent, title: string) {
		if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)
			return;
		const a = e.currentTarget as HTMLAnchorElement;
		e.preventDefault();
		const result = await preloadData(a.href);
		if (result.type !== 'loaded' || result.status !== 200) {
			await goto(a.href);
			return;
		}
		const record: OpenRecord = { href: a.pathname, title, data: result.data };
		await goto(a.href, { state: { record } as App.PageState, shallow: true });
	}
</script>

<svelte:head><title>Items · {appName}</title></svelte:head>

{#snippet addItem()}
	<Button href="/reference/records/new" onclick={(e: MouseEvent) => inSheet(e, 'Add item')}>
		Add item
	</Button>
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
							onclick={(e: MouseEvent) => inSheet(e, `Edit ${item.name}`)}
						>
							Edit
						</Button>
					</RowList.Row>
				{/each}
			</RowList.Root>
		{/if}
	</Page.Main>
</Page.Root>

{#if open}
	<FormSheet title={open.title} open onClose={() => history.back()}>
		{#if open.href.endsWith('/new')}
			<NewItem data={open.data as never} form={page.form as never} />
		{:else}
			<EditItem data={open.data as never} form={page.form as never} />
		{/if}
	</FormSheet>
{/if}
