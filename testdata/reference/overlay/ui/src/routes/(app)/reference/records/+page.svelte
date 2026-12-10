<script lang="ts">
	import { goto, preloadData } from '$app/navigation';
	import { page } from '$app/state';
	import { Badge, Button, FormSheet, PageHeader, Table } from '@hom3lab/tenant-kit-ui';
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

<PageHeader title="Items" description="A record list whose forms open in sheets">
	{#snippet actions()}
		<Button href="/reference/records/new" onclick={(e: MouseEvent) => inSheet(e, 'Add item')}>
			Add item
		</Button>
	{/snippet}
</PageHeader>

{#if data.items.length === 0}
	<div
		class="flex max-w-180 flex-col items-start gap-2 rounded-(--radius-card-section) border px-4 py-6"
	>
		<h2 class="text-(length:--font-size-section) font-heading">No items yet</h2>
		<p class="text-muted-foreground">Add the first one; it shows here.</p>
	</div>
{:else}
	<div class="max-w-180">
		<Table.Root label="Items">
			<Table.Caption class="sr-only">Items</Table.Caption>
			<Table.Header>
				<Table.Row>
					<Table.Head>Name</Table.Head>
					<Table.Head>Kind</Table.Head>
					<Table.Head>Due</Table.Head>
					<Table.Head><span class="sr-only">Actions</span></Table.Head>
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each data.items as item (item.id)}
					<Table.Row>
						<Table.Head
							scope="row"
							class="font-medium [overflow-wrap:anywhere] whitespace-normal text-foreground"
						>
							{item.name}
						</Table.Head>
						<Table.Cell><Badge variant="secondary">{item.kind}</Badge></Table.Cell>
						<Table.Cell>
							<time datetime={item.due}>
								{dateFormat.format(new Date(`${item.due}T00:00:00Z`))}
							</time>
						</Table.Cell>
						<Table.Cell class="text-right">
							<Button
								variant="outline"
								href="/reference/records/{item.id}/edit"
								aria-label="Edit {item.name}"
								onclick={(e: MouseEvent) => inSheet(e, `Edit ${item.name}`)}
							>
								Edit
							</Button>
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	</div>
{/if}

{#if open}
	<FormSheet title={open.title} open onClose={() => history.back()}>
		{#if open.href.endsWith('/new')}
			<NewItem data={open.data as never} form={page.form as never} />
		{:else}
			<EditItem data={open.data as never} form={page.form as never} />
		{/if}
	</FormSheet>
{/if}
