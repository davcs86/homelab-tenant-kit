<script lang="ts">
	import { tick } from 'svelte';
	import * as AlertDialog from '../components/alert-dialog/index.js';
	import * as Alert from '../components/alert/index.js';
	import { Badge } from '../components/badge/index.js';
	import { Spinner } from '../components/spinner/index.js';
	import { Button } from '../components/button/index.js';
	import * as Sheet from '../components/sheet/index.js';
	import type { Entry, Outbox, OutboxStatus, Store } from '../offline/index.js';

	// The sync sheet (PATTERNS P15): what waits, what the API refused, what is stuck. Nothing is dropped without the person.
	let {
		open = $bindable(false),
		outbox,
		store,
		names,
		updateReady,
		updateHeld,
		onUpdate
	}: {
		open?: boolean;
		outbox: Outbox;
		store: Store;
		names: Record<string, string>;
		updateReady: boolean;
		/** What to say in place of "Update ready", while the page runs something that a reload would end. */
		updateHeld?: string;
		/**
		 * The button is busy, and the sheet stays open, until what it returns has settled. The signal aborts when the sheet
		 * closes after that, or when the person asks again: nothing may reload the page for this call any more.
		 */
		onUpdate: (signal: AbortSignal) => void | Promise<void>;
	} = $props();

	// Entries that share a group, a state and a refusal are one row; the row's actions act on exactly the entries it shows.
	type Row = { key: string; entries: Entry[] };

	let status = $state<OutboxStatus>();
	let entries = $state<Entry[]>([]);
	let phase = $state<'loading' | 'ready' | 'failed'>('loading');
	let confirming = $state<Row>();
	let confirmOpen = $state(false);
	let note = $state<{ key: string; text: string }>();
	let title = $state<HTMLElement | null>(null);
	let loads = 0;
	let updating = $state(false);
	let attempt: AbortController | undefined;

	const rows = $derived.by(() => {
		const out: Row[] = [];
		for (const e of entries) {
			const key =
				e.group === undefined
					? `entry:${e.id}`
					: `group:${e.group}:${e.state}:${e.refusal?.name ?? ''}`;
			const row = out.find((r) => r.key === key);
			if (row) row.entries.push(e);
			else out.push({ key, entries: [e] });
		}
		return out;
	});

	async function load(): Promise<void> {
		const mine = ++loads;
		const next = await store.entries().catch(() => undefined);
		if (mine !== loads) return;
		if (next) entries = next;
		phase = next ? 'ready' : 'failed';
	}

	$effect(() => {
		if (!open) return;
		phase = 'loading';
		return outbox.status.subscribe((s) => {
			status = s;
			void load();
		});
	});

	async function update(): Promise<void> {
		attempt?.abort();
		const { signal } = (attempt = new AbortController());
		updating = true;
		try {
			await onUpdate(signal);
		} finally {
			updating = false;
		}
	}

	$effect(() => {
		if (open) return () => attempt?.abort();
	});

	// "/acme.v1.Rides/ArchiveRide" is "Archive ride" where the app gives no name.
	const nameOf = (e: Entry) => names[e.method] ?? inWords(e.method.split('/').at(-1)!);
	const inWords = (name: string) =>
		name.charAt(0) + name.slice(1).replace(/[A-Z]+/g, (capitals) => ` ${capitals.toLowerCase()}`);

	function age(createdAt: string): string {
		const minutes = Math.floor((Date.now() - Date.parse(createdAt)) / 60_000);
		if (!(minutes >= 1)) return 'just now';
		const [n, unit] =
			minutes < 60
				? [minutes, 'minute']
				: minutes < 1440
					? [Math.floor(minutes / 60), 'hour']
					: [Math.floor(minutes / 1440), 'day'];
		return `${n} ${unit}${n === 1 ? '' : 's'} ago`;
	}

	const refusalOf = (e: Entry) =>
		e.refusal ? `${e.refusal.name}${e.refusal.field ? ` (${e.refusal.field})` : ''}` : '';

	function details(e: Entry): string {
		return [
			`Method: ${nameOf(e)}`,
			`Procedure: ${e.method}`,
			`Created: ${e.createdAt}`,
			`State: ${e.state}`,
			...(e.refusal ? [`Refusal: ${e.refusal.name}`] : []),
			...(e.refusal?.field ? [`Field: ${e.refusal.field}`] : [])
		].join('\n');
	}

	async function copy(row: Row): Promise<void> {
		note = undefined;
		const ok = await Promise.resolve()
			.then(() => navigator.clipboard.writeText(row.entries.map(details).join('\n\n')))
			.then(() => true)
			.catch(() => false);
		note = { key: row.key, text: ok ? 'Copied' : "Couldn't copy" };
	}

	async function discard(row: Row): Promise<void> {
		confirmOpen = false;
		note = undefined;
		const done = await store
			.discard({ ids: row.entries.map((e) => e.id) })
			.then(() => true)
			.catch(() => false);
		if (!done) note = { key: row.key, text: "Couldn't discard" };
		await load();
		// The row is gone, and with it the focus.
		if (done) {
			await tick();
			title?.focus();
		}
	}

	async function retry(row: Row): Promise<void> {
		note = undefined;
		let failed = false;
		for (const e of row.entries) {
			await outbox.retryStuck(e.id).catch(() => (failed = true));
		}
		if (failed) note = { key: row.key, text: "Couldn't try again" };
		await load();
	}
</script>

<!-- What the person types on the page under a sheet closed too early is lost with the reload. -->
<Sheet.Root bind:open={() => open, (next) => (open = next || updating)}>
	<Sheet.Content>
		<Sheet.Header>
			<Sheet.Title bind:ref={title} tabindex={-1}>Sync</Sheet.Title>
			<Sheet.Description class="sr-only">
				Changes saved on this phone and not yet sent.
			</Sheet.Description>
		</Sheet.Header>
		{#if status?.persisted === false}
			<Alert.Root>
				<Alert.Description>The browser may remove unsent changes</Alert.Description>
			</Alert.Root>
		{/if}
		{#if updateReady && updateHeld}
			<p class="text-(length:--font-size-body) text-muted-foreground">{updateHeld}</p>
		{:else if updateReady}
			<Button variant="outline" disabled={updating} aria-busy={updating} onclick={update}>
				Update ready
			</Button>
		{/if}
		{#if phase === 'loading'}
			<Spinner />
		{:else if phase === 'failed'}
			<Alert.Root variant="destructive">
				<Alert.Description>Couldn't read what is saved on this phone.</Alert.Description>
			</Alert.Root>
			<Button onclick={load}>Try again</Button>
		{:else if rows.length === 0}
			<p class="text-(length:--font-size-body) text-muted-foreground">
				Nothing is waiting to be sent.
			</p>
		{:else}
			<ul class="grid divide-y divide-border">
				{#each rows as row (row.key)}
					{@const [first] = row.entries}
					<li class="grid gap-2 py-3 first:pt-0 last:pb-0">
						<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
							<span class="font-(--control-weight) wrap-anywhere">{nameOf(first)}</span>
							{#if row.entries.length > 1}
								<Badge>{row.entries.length} changes</Badge>
							{/if}
							<span class="text-(length:--font-size-secondary-sm) text-muted-foreground">
								{age(first.createdAt)}
							</span>
						</div>
						{#if first.state === 'refused'}
							<p class="text-(length:--font-size-secondary-sm) wrap-anywhere">
								This couldn't be saved to your account: {refusalOf(first)}. It's kept here until you
								discard it.
							</p>
						{:else if first.state === 'stuck'}
							<p class="text-(length:--font-size-secondary-sm)">
								Something went wrong on our side and this hasn't been sent. Try again, or discard
								it.
							</p>
						{/if}
						{#if first.state !== 'waiting'}
							<div class="flex flex-wrap items-center gap-2">
								{#if first.state === 'stuck'}
									<Button variant="outline" onclick={() => retry(row)}>Try again</Button>
								{/if}
								<Button
									variant="outline"
									onclick={() => {
										confirming = row;
										confirmOpen = true;
									}}
								>
									Discard
								</Button>
								<Button variant="outline" onclick={() => copy(row)}>Copy details</Button>
								{#if note?.key === row.key}
									<span
										role="status"
										class="text-(length:--font-size-secondary-sm) text-muted-foreground"
									>
										{note.text}
									</span>
								{/if}
							</div>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
		<Sheet.Footer>
			<Button size="lg" disabled={updating} onclick={() => (open = false)}>Done</Button>
		</Sheet.Footer>
	</Sheet.Content>
</Sheet.Root>

<AlertDialog.Root bind:open={confirmOpen}>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>
				{#if confirming && confirming.entries.length > 1}
					Discard {confirming.entries.length} changes: {nameOf(confirming.entries[0])}?
				{:else if confirming}
					Discard {nameOf(confirming.entries[0])}?
				{/if}
			</AlertDialog.Title>
			<AlertDialog.Description>
				It is removed from this phone and will not be sent.
			</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Action variant="destructive" onclick={() => confirming && discard(confirming)}>
				Discard
			</AlertDialog.Action>
			<AlertDialog.Cancel>Keep it</AlertDialog.Cancel>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
