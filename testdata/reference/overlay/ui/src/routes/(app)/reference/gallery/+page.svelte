<script lang="ts">
	import { page } from '$app/state';
	import {
		Alert,
		AlertDialog,
		Badge,
		Button,
		Card,
		Checkbox,
		Collapsible,
		Dialog,
		Field,
		FormErrorSummary,
		Input,
		Label,
		PageHeader,
		Progress,
		RadioGroup,
		Separator,
		Sheet,
		Spinner,
		Switch,
		Table,
		Tabs,
		Textarea,
		Toggle,
		ToggleGroup,
		buttonVariants,
		toast
	} from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../lib/app.js';

	// The reference tenant's component gallery: every kit component in each of its states. `?section=` shows one
	// section, or a group of small ones, as the reference baselines capture it; without it, every section.
	const SECTIONS = [
		['buttons', 'Buttons'],
		['badges', 'Badges'],
		['alerts', 'Alerts'],
		['cards', 'Cards'],
		['fields', 'Fields'],
		['choices', 'Choices'],
		['disclosure', 'Tabs and disclosure'],
		['progress', 'Progress'],
		['table', 'Table'],
		['headers', 'Page headers'],
		['error-summary', 'Error summary'],
		['overlays', 'Dialogs, sheets and toasts']
	] as const;
	type Section = (typeof SECTIONS)[number][0];
	const GROUPS: Record<string, { title: string; sections: Section[] }> = {
		'badges-and-alerts': { title: 'Badges and alerts', sections: ['badges', 'alerts'] },
		'disclosure-and-progress': {
			title: 'Disclosure and progress',
			sections: ['disclosure', 'progress']
		},
		'table-and-headers': { title: 'Table and page headers', sections: ['table', 'headers'] }
	};

	const only = $derived(page.url.searchParams.get('section'));
	const shown = (id: Section) =>
		only === null || only === id || (GROUPS[only]?.sections.includes(id) ?? false);
	const title = $derived(
		only === null ? undefined : (GROUPS[only]?.title ?? SECTIONS.find(([id]) => id === only)?.[1])
	);

	let radio = $state('weekly');
	let toggles = $state<string[]>(['read']);

	function toastWithUndo() {
		toast.dismiss();
		toast('Item archived.', { action: { label: 'Undo', onClick: () => {} } });
	}
	function plainToast() {
		toast.dismiss();
		toast('Item saved.');
	}
	function failureToast() {
		toast.dismiss();
		toast.failure("No connection, so this wasn't saved. Try again when you're back online.", {
			retry: () => {}
		});
	}
</script>

<svelte:head><title>{title ? `${title} · ` : ''}Gallery · {appName}</title></svelte:head>

<PageHeader
	title={title ?? 'Gallery'}
	description="Every component of the kit, in each state it has."
/>

{#if only === null}
	<nav aria-label="Sections" class="mb-6">
		<ul class="flex flex-wrap gap-2">
			{#each SECTIONS as [id, label] (id)}
				<li><Button variant="outline" href="?section={id}">{label}</Button></li>
			{/each}
		</ul>
	</nav>
{/if}

<div class="flex max-w-180 flex-col gap-4.5">
	{#if shown('buttons')}
		<section aria-labelledby="buttons" class="flex flex-col gap-3">
			<h2 id="buttons" class="text-(length:--font-size-section) font-heading">Buttons</h2>
			<div class="flex flex-wrap items-center gap-2">
				<Button>Default</Button>
				<Button variant="secondary">Secondary</Button>
				<Button variant="outline">Outline</Button>
				<Button variant="ghost">Ghost</Button>
				<Button variant="destructive">Delete</Button>
				<Button variant="link">Link</Button>
			</div>
			<div class="flex flex-wrap items-center gap-2">
				<Button disabled>Default</Button>
				<Button variant="secondary" disabled>Secondary</Button>
				<Button variant="outline" disabled>Outline</Button>
				<Button variant="ghost" disabled>Ghost</Button>
				<Button variant="destructive" disabled>Delete</Button>
				<Button variant="link" disabled>Link</Button>
			</div>
			<div class="flex flex-wrap items-center gap-2">
				<Button size="sm">Small</Button>
				<Button>Default</Button>
				<Button size="lg">Large</Button>
				<Button size="xl">Extra large</Button>
				<Button size="icon" aria-label="Edit" title="Edit">E</Button>
			</div>
			<div class="flex flex-wrap items-center gap-2">
				<Button href="/reference/gallery">A link</Button>
				<Button href="/reference/gallery" disabled>A disabled link</Button>
				<Button disabled aria-busy="true"><Spinner label="Saving" />Saving</Button>
			</div>
		</section>
	{/if}

	{#if shown('badges')}
		<section aria-labelledby="badges" class="flex flex-col gap-3">
			<h2 id="badges" class="text-(length:--font-size-section) font-heading">Badges</h2>
			<div class="flex flex-wrap items-center gap-2">
				<Badge>Default</Badge>
				<Badge variant="secondary">Secondary</Badge>
				<Badge variant="outline">Outline</Badge>
				<Badge variant="destructive">Destructive</Badge>
			</div>
		</section>
	{/if}

	{#if shown('alerts')}
		<section aria-labelledby="alerts" class="flex flex-col gap-3">
			<h2 id="alerts" class="text-(length:--font-size-section) font-heading">Alerts</h2>
			<Alert.Root>
				<Alert.Title>Saved</Alert.Title>
				<Alert.Description>The item was saved and is shown in the list.</Alert.Description>
			</Alert.Root>
			<Alert.Root>
				<Alert.Description>A status with a description only.</Alert.Description>
			</Alert.Root>
			<Alert.Root variant="destructive">
				<Alert.Title>Couldn't save.</Alert.Title>
				<Alert.Description>The name is already used by another item.</Alert.Description>
			</Alert.Root>
		</section>
	{/if}

	{#if shown('cards')}
		<section aria-labelledby="cards" class="flex flex-col gap-3">
			<h2 id="cards" class="text-(length:--font-size-section) font-heading">Cards</h2>
			<Card.Root>
				<Card.Header>
					<Card.Title>A section card</Card.Title>
					<Card.Description>For forms, settings and page sections.</Card.Description>
				</Card.Header>
				<Card.Content>Its content, twelve pixels below the header.</Card.Content>
				<Card.Footer>A footer</Card.Footer>
			</Card.Root>
			<Card.Root tier="summary">
				<Card.Content>A summary card, for summaries and rows.</Card.Content>
			</Card.Root>
			<Card.Root tier="item">
				<Card.Content>An item card, for dense lists.</Card.Content>
			</Card.Root>
		</section>
	{/if}

	{#if shown('fields')}
		<section aria-labelledby="fields" class="flex max-w-112 flex-col gap-3.5">
			<h2 id="fields" class="text-(length:--font-size-section) font-heading">Fields</h2>
			<Field label="Name">
				{#snippet children(control)}<Input {...control} name="name" />{/snippet}
			</Field>
			<Field label="Filled">
				{#snippet children(control)}<Input
						{...control}
						name="filled"
						value="Quarterly report"
					/>{/snippet}
			</Field>
			<Field label="With a hint" hint="Shown under the label, before any error">
				{#snippet children(control)}<Input {...control} name="hinted" />{/snippet}
			</Field>
			<Field label="Refused" error="Enter a name of 3 characters or more">
				{#snippet children(control)}<Input {...control} name="refused" value="ab" />{/snippet}
			</Field>
			<Field label="Disabled">
				{#snippet children(control)}<Input
						{...control}
						name="disabled"
						value="Not editable"
						disabled
					/>{/snippet}
			</Field>
			<Field label="Focused">
				{#snippet children(control)}<Input {...control} name="focused" />{/snippet}
			</Field>
			<div class="flex flex-col gap-1.5">
				<Label for="notes">Notes</Label>
				<Textarea id="notes" name="notes" value="A longer note, on two lines when it needs them." />
			</div>
			<div class="flex flex-col gap-1.5">
				<Label for="notes-refused">Refused notes</Label>
				<Textarea id="notes-refused" name="notes-refused" aria-invalid="true" value="Too long" />
			</div>
		</section>
	{/if}

	{#if shown('choices')}
		<section aria-labelledby="choices" class="flex max-w-112 flex-col gap-4">
			<h2 id="choices" class="text-(length:--font-size-section) font-heading">Choices</h2>
			<fieldset class="flex flex-col">
				<legend class="pb-1 text-(length:--font-size-secondary-sm) font-(--control-weight)">
					Checkboxes
				</legend>
				<Checkbox name="box" value="off">Not checked</Checkbox>
				<Checkbox name="box" value="on" checked>Checked</Checkbox>
				<Checkbox name="box" value="some" indeterminate>Some of them</Checkbox>
				<Checkbox name="box" value="disabled" disabled>Disabled</Checkbox>
				<Checkbox name="box" value="disabled-on" checked disabled>Disabled and checked</Checkbox>
			</fieldset>
			<RadioGroup.Root legend="How often" name="often" bind:value={radio}>
				<RadioGroup.Item value="daily" description="Every morning.">Daily</RadioGroup.Item>
				<RadioGroup.Item value="weekly" description="On Mondays.">Weekly</RadioGroup.Item>
				<RadioGroup.Item value="never" disabled>Never</RadioGroup.Item>
			</RadioGroup.Root>
			<div class="flex flex-col">
				<div class="flex items-center gap-3">
					<Switch id="switch-off" />
					<Label for="switch-off">Off</Label>
				</div>
				<div class="flex items-center gap-3">
					<Switch id="switch-on" checked />
					<Label for="switch-on">On</Label>
				</div>
				<div class="flex items-center gap-3">
					<Switch id="switch-disabled" disabled />
					<Label for="switch-disabled">Disabled</Label>
				</div>
			</div>
			<div class="flex flex-wrap items-center gap-2">
				<Toggle>Not pressed</Toggle>
				<Toggle pressed>Pressed</Toggle>
				<Toggle disabled>Disabled</Toggle>
			</div>
			<ToggleGroup.Root type="multiple" bind:value={toggles} aria-label="Show">
				<ToggleGroup.Item value="read">Read</ToggleGroup.Item>
				<ToggleGroup.Item value="write">Write</ToggleGroup.Item>
				<ToggleGroup.Item value="manage">Manage</ToggleGroup.Item>
			</ToggleGroup.Root>
		</section>
	{/if}

	{#if shown('disclosure')}
		<section aria-labelledby="disclosure" class="flex flex-col gap-4">
			<h2 id="disclosure" class="text-(length:--font-size-section) font-heading">
				Tabs and disclosure
			</h2>
			<Tabs.Root value="first">
				<Tabs.List aria-label="Views">
					<Tabs.Trigger value="first">First</Tabs.Trigger>
					<Tabs.Trigger value="second">Second</Tabs.Trigger>
					<Tabs.Trigger value="third">Third</Tabs.Trigger>
				</Tabs.List>
				<Tabs.Content value="first">The first panel.</Tabs.Content>
				<Tabs.Content value="second">The second panel.</Tabs.Content>
				<Tabs.Content value="third">The third panel.</Tabs.Content>
			</Tabs.Root>
			<Collapsible.Root>
				<Collapsible.Trigger>Closed details</Collapsible.Trigger>
				<Collapsible.Content>Hidden until opened.</Collapsible.Content>
			</Collapsible.Root>
			<Collapsible.Root open>
				<Collapsible.Trigger>Open details</Collapsible.Trigger>
				<Collapsible.Content>Shown, since this group starts open.</Collapsible.Content>
			</Collapsible.Root>
			<p>Above a separator</p>
			<Separator />
			<div class="flex h-10 items-center gap-3">
				<span>Left</span>
				<Separator orientation="vertical" />
				<span>Right</span>
			</div>
		</section>
	{/if}

	{#if shown('progress')}
		<section aria-labelledby="progress" class="flex max-w-112 flex-col gap-3">
			<h2 id="progress" class="text-(length:--font-size-section) font-heading">Progress</h2>
			<Progress value={30} aria-label="Uploaded, 30 percent" />
			<Progress value={100} aria-label="Uploaded, all of it" />
			<Progress value={null} aria-label="Waiting" />
			<p class="flex items-center gap-2"><Spinner label="Loading" />Loading</p>
		</section>
	{/if}

	{#if shown('table')}
		<section aria-labelledby="table" class="flex flex-col gap-3">
			<h2 id="table" class="text-(length:--font-size-section) font-heading">Table</h2>
			<Table.Root label="Items">
				<Table.Caption>Items in this example</Table.Caption>
				<Table.Header>
					<Table.Row>
						<Table.Head>Name</Table.Head>
						<Table.Head>Kind</Table.Head>
						<Table.Head>Status</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					<Table.Row>
						<Table.Head scope="row" class="font-medium text-foreground">
							Quarterly report
						</Table.Head>
						<Table.Cell>Document</Table.Cell>
						<Table.Cell><Badge variant="secondary">Open</Badge></Table.Cell>
					</Table.Row>
					<Table.Row>
						<Table.Head scope="row" class="font-medium text-foreground">Stock count</Table.Head>
						<Table.Cell>Task</Table.Cell>
						<Table.Cell><Badge variant="outline">Done</Badge></Table.Cell>
					</Table.Row>
				</Table.Body>
			</Table.Root>
		</section>
	{/if}

	{#if shown('headers')}
		<section aria-labelledby="headers" class="flex flex-col gap-3">
			<h2 id="headers" class="text-(length:--font-size-section) font-heading">Page headers</h2>
			<Card.Root class="px-4">
				<PageHeader title="Items" description="Every item, newest first">
					{#snippet actions()}<Button>Add item</Button>{/snippet}
				</PageHeader>
			</Card.Root>
			<Card.Root class="px-4">
				<PageHeader
					title="Item settings"
					back={{ href: '/reference/gallery', label: 'Gallery' }}
					rule
				/>
			</Card.Root>
		</section>
	{/if}

	{#if shown('error-summary')}
		<section aria-labelledby="error-summary" class="flex max-w-112 flex-col gap-3">
			<h2 id="error-summary" class="text-(length:--font-size-section) font-heading">
				Error summary
			</h2>
			<FormErrorSummary
				errors={[
					{ field: 'summary-name', message: 'Enter a name' },
					{ message: 'Choose at least one kind' }
				]}
			/>
			<Field id="summary-name" label="Name" error="Enter a name">
				{#snippet children(control)}<Input {...control} name="summary-name" />{/snippet}
			</Field>
		</section>
	{/if}

	{#if shown('overlays')}
		<section aria-labelledby="overlays" class="flex flex-col gap-3">
			<h2 id="overlays" class="text-(length:--font-size-section) font-heading">
				Dialogs, sheets and toasts
			</h2>
			<div class="flex flex-wrap items-center gap-2">
				<Dialog.Root>
					<Dialog.Trigger class={buttonVariants({ variant: 'outline' })}>
						Open a dialog
					</Dialog.Trigger>
					<Dialog.Content>
						<Dialog.Header>
							<Dialog.Title>Item details</Dialog.Title>
							<Dialog.Description>What the item holds, and when it changed.</Dialog.Description>
						</Dialog.Header>
						<Dialog.Footer>
							<Dialog.Close class={buttonVariants({ size: 'lg' })}>Close</Dialog.Close>
						</Dialog.Footer>
					</Dialog.Content>
				</Dialog.Root>
				<AlertDialog.Root>
					<AlertDialog.Trigger class={buttonVariants({ variant: 'outline' })}>
						Delete an item
					</AlertDialog.Trigger>
					<AlertDialog.Content>
						<AlertDialog.Header>
							<AlertDialog.Title>Delete this item?</AlertDialog.Title>
							<AlertDialog.Description>It cannot be brought back.</AlertDialog.Description>
						</AlertDialog.Header>
						<AlertDialog.Footer>
							<AlertDialog.Cancel>Keep it</AlertDialog.Cancel>
							<AlertDialog.Action variant="destructive">Delete item</AlertDialog.Action>
						</AlertDialog.Footer>
					</AlertDialog.Content>
				</AlertDialog.Root>
				<Sheet.Root>
					<Sheet.Trigger class={buttonVariants({ variant: 'outline' })}>Open a sheet</Sheet.Trigger>
					<Sheet.Content>
						<Sheet.Header>
							<Sheet.Title>New note</Sheet.Title>
							<Sheet.Description>Write it, then save.</Sheet.Description>
						</Sheet.Header>
						<Field label="Note">
							{#snippet children(control)}<Input {...control} name="note" />{/snippet}
						</Field>
						<Sheet.Footer>
							<Sheet.Close class={buttonVariants({ size: 'lg' })}>Save</Sheet.Close>
							<Sheet.Close class={buttonVariants({ variant: 'outline', size: 'lg' })}>
								Cancel
							</Sheet.Close>
						</Sheet.Footer>
					</Sheet.Content>
				</Sheet.Root>
			</div>
			<div class="flex flex-wrap items-center gap-2">
				<Button variant="outline" onclick={plainToast}>Show a toast</Button>
				<Button variant="outline" onclick={toastWithUndo}>Show a toast with Undo</Button>
				<Button variant="outline" onclick={failureToast}>Show a failure toast</Button>
			</div>
		</section>
	{/if}
</div>
