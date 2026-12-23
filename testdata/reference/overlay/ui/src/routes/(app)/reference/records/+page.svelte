<script lang="ts">
	import { goto, preloadData } from '$app/navigation';
	import { page, updated } from '$app/state';
	import {
		Badge,
		Button,
		closeDrawer,
		EmptyState,
		FormSheet,
		openOnce,
		Page,
		PageHeader,
		SENTENCES,
		Table,
		toast
	} from '@hom3lab/tenant-kit-ui';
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

	function inSheet(e: MouseEvent, title: string) {
		if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)
			return;
		const a = e.currentTarget as HTMLAnchorElement;
		e.preventDefault();
		void openOnce(a.href, async (latest) => {
			const online = navigator.onLine;
			const result = await preloadData(a.href);
			// No answer, or none from a working server: the list stays. After a deploy the page's files are gone: go there.
			const failed =
				result.type === 'error' && result.status >= 500 && !(await updated.check());
			// Another link was tapped meanwhile.
			if (!(await latest())) return;
			if (failed) {
				const retry = () => a.click();
				toast.failure(online ? SENTENCES.serverError : SENTENCES.offline, { retry });
				return;
			}
			if (result.type !== 'loaded' || result.status !== 200) {
				await goto(a.href);
				return;
			}
			const record: OpenRecord = { href: a.pathname, title, data: result.data };
			// The sheet gives the focus back to what has it now, and not every browser focuses a tapped link.
			a.focus({ preventScroll: true });
			await goto(a.href, { state: { record } as App.PageState, shallow: true });
		});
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
	{#if data.items.length === 0}
		<Page.Main>
			<EmptyState title="No items yet" description="An item you add shows here.">
				{@render addItem()}
			</EmptyState>
		</Page.Main>
	{:else}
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
	{/if}
</Page.Root>

{#if open}
	<FormSheet title={open.title} open onClose={closeDrawer}>
		{#if open.href.endsWith('/new')}
			<NewItem data={open.data as never} form={page.form as never} />
		{:else}
			<EditItem data={open.data as never} form={page.form as never} />
		{/if}
	</FormSheet>
{/if}
