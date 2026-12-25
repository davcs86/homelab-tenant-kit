<script lang="ts">
	import { FormActions, FormFrame, Page, PageHeader } from '../../src/lib/index.js';

	let {
		form = 'columns',
		message,
		class: className
	}: { form?: 'plain' | 'columns' | 'own grid'; message?: string; class?: string } = $props();
</script>

{#snippet box(id: string)}
	<div data-testid={id} class="h-10 border">{id}</div>
{/snippet}

<FormFrame documentTitle="Add user" answer={{ message }} class={className}>
	{#snippet chrome()}<PageHeader title="Add user" />{/snippet}
	{#if form === 'plain'}
		<form aria-label="Add user" class="flex flex-col gap-3.5">
			{@render box('primary')}
		</form>
	{:else if form === 'own grid'}
		<form aria-label="Add user" class="grid gap-3.5 xl:grid-cols-[448px_448px] xl:gap-x-6">
			{@render box('primary')}
			{@render box('optional')}
		</form>
	{:else}
		<form aria-label="Add user" class="flex flex-col gap-3.5">
			{@render box('summary')}
			<Page.Columns>
				<Page.Main>
					{@render box('primary')}
					{@render box('second')}
				</Page.Main>
				<Page.Aside>
					<div data-testid="optional" class="h-60 border">optional</div>
				</Page.Aside>
				<FormActions><button type="submit" data-testid="save">Save</button></FormActions>
			</Page.Columns>
		</form>
	{/if}
</FormFrame>
