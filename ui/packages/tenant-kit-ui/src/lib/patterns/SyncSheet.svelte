<script lang="ts">
	import * as AlertDialog from '../components/alert-dialog/index.js';
	import * as Alert from '../components/alert/index.js';
	import { Badge } from '../components/badge/index.js';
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
		onUpdate
	}: {
		open?: boolean;
		outbox: Outbox;
		store: Store;
		names: Record<string, string>;
		updateReady: boolean;
		onUpdate: () => void;
	} = $props();

	// Entries that share a group and a state are one row; the row's actions act on all of them.
	type Row = { key: string; entries: Entry[] };

	let status = $state<OutboxStatus>();
	let entries = $state<Entry[]>([]);
	let confirming = $state<Row>();
	let copied = $state<{ key: string; ok: boolean }>();
	let loads = 0;

	const rows = $derived.by(() => {
		const out: Row[] = [];
		for (const e of entries) {
			const key = e.group === undefined ? `entry:${e.id}` : `group:${e.group}:${e.state}`;
			const row = out.find((r) => r.key === key);
			if (row) row.entries.push(e);
			else out.push({ key, entries: [e] });
		}
		return out;
	});

	async function load(): Promise<void> {
		const mine = ++loads;
		const next = await store.entries().catch(() => undefined);
		if (next && mine === loads) entries = next;
	}

	$effect(() => {
		if (!open) return;
		return outbox.status.subscribe((s) => {
			status = s;
			void load();
		});
	});

	const nameOf = (e: Entry) => names[e.method] ?? e.method;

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
		const ok = await navigator.clipboard
			.writeText(row.entries.map(details).join('\n\n'))
			.then(() => true)
			.catch(() => false);
		copied = { key: row.key, ok };
	}

	async function discard(row: Row): Promise<void> {
		const [first] = row.entries;
		await store.discard(
			first.group === undefined
				? { ids: [first.id] }
				: { group: first.group, states: [first.state] }
		);
		confirming = undefined;
		await load();
	}

	async function retry(row: Row): Promise<void> {
		for (const e of row.entries) await outbox.retryStuck(e.id);
		await load();
	}
</script>

<Sheet.Root bind:open>
	<Sheet.Content>
		<Sheet.Header>
			<Sheet.Title>Sync</Sheet.Title>
			<Sheet.Description class="sr-only">
				Changes saved on this phone and not yet sent.
			</Sheet.Description>
		</Sheet.Header>
		{#if status?.persisted === false}
			<Alert.Root>
				<Alert.Description>The browser may remove unsent changes</Alert.Description>
			</Alert.Root>
		{/if}
		{#if updateReady}
			<Button variant="outline" onclick={onUpdate}>Update ready</Button>
		{/if}
		{#if rows.length === 0}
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
									<Button onclick={() => retry(row)}>Try again</Button>
								{/if}
								<Button variant="outline" onclick={() => (confirming = row)}>Discard</Button>
								<Button variant="outline" onclick={() => copy(row)}>Copy details</Button>
								{#if copied?.key === row.key}
									<span
										role="status"
										class="text-(length:--font-size-secondary-sm) text-muted-foreground"
									>
										{copied.ok ? 'Copied' : "Couldn't copy"}
									</span>
								{/if}
							</div>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
		<Sheet.Footer>
			<Button size="lg" onclick={() => (open = false)}>Done</Button>
		</Sheet.Footer>
	</Sheet.Content>
</Sheet.Root>

<AlertDialog.Root
	open={confirming !== undefined}
	onOpenChange={(next) => {
		if (!next) confirming = undefined;
	}}
>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>
				Discard {confirming ? nameOf(confirming.entries[0]) : ''}?
			</AlertDialog.Title>
			<AlertDialog.Description>
				It is removed from this phone and will not be sent.
			</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Keep it</AlertDialog.Cancel>
			<AlertDialog.Action variant="destructive" onclick={() => confirming && discard(confirming)}>
				Discard
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
