<script lang="ts">
	import { page } from '$app/state';
	import { Button, PageHeader, SyncSheet, SyncStatus } from '@hom3lab/tenant-kit-ui';
	import type { Entry, Outbox, OutboxStatus, Store, Unsent } from '@hom3lab/tenant-kit-ui/offline';
	import { appName } from '../../../../lib/app.js';

	// The offline components (PATTERNS P15, VERIFICATION §2 item 7) from fixed props: every word of SyncStatus, with
	// and without deferSignIn, and SyncSheet over an outbox and store that hold fixed entries. Nothing is stored.
	const only = $derived(page.url.searchParams.get('section'));

	const idle: OutboxStatus = {
		state: 'idle',
		waiting: 0,
		refused: 0,
		stuck: 0,
		persisted: true,
		reloadNeeded: false
	};
	const UNSENT: Unsent = {
		count: 1,
		sentence: '1 recording is on this device only.',
		href: '/reference/records',
		link: 'Your recordings'
	};
	const STATUSES: { status: OutboxStatus; deferSignIn?: string }[] = [
		{ status: idle },
		{ status: { ...idle, state: 'draining', waiting: 2 } },
		{ status: { ...idle, state: 'offline', waiting: 3 } },
		{ status: { ...idle, state: 'sign_in', waiting: 2 } },
		{
			status: { ...idle, state: 'sign_in', waiting: 2 },
			deferSignIn: 'Sign in once you have finished here.'
		},
		{ status: { ...idle, state: 'blocked', waiting: 4, refused: 1, stuck: 1 } },
		{ status: { ...idle, unsent: UNSENT } }
	];

	// Ages against the reference's fixed clock, 2026-12-01T12:00:00Z.
	const ADD = '/reference.v1.RecordsService/AddRecord';
	const entry = (over: Partial<Entry> & Pick<Entry, 'id' | 'createdAt'>): Entry => ({
		userId: 'ref-admin',
		method: ADD,
		body: {},
		state: 'waiting',
		attempts: 0,
		serverErrors: 0,
		...over
	});
	const ENTRIES: Entry[] = [
		entry({ id: 'waiting-1', createdAt: '2026-12-01T11:55:00Z' }),
		...['group-1', 'group-2', 'group-3'].map((id) =>
			entry({ id, createdAt: '2026-12-01T09:30:00Z', group: 'batch-7' })
		),
		entry({
			id: 'refused-1',
			method: '/reference.v1.RecordsService/RenameRecord',
			createdAt: '2026-11-30T08:00:00Z',
			state: 'refused',
			attempts: 1,
			refusal: { name: 'title_taken', field: 'title' }
		}),
		entry({
			id: 'stuck-1',
			method: '/reference.v1.RecordsService/ArchiveRecord',
			createdAt: '2026-11-28T16:00:00Z',
			state: 'stuck',
			attempts: 5,
			serverErrors: 5
		})
	];
	const NAMES: Record<string, string> = {
		[ADD]: 'Add record',
		'/reference.v1.RecordsService/RenameRecord': 'Rename record'
	};
	const REFUSALS = { title_taken: 'Another record has this title' };
	const sheetStatus: OutboxStatus = {
		state: 'blocked',
		waiting: 4,
		refused: 1,
		stuck: 1,
		persisted: false,
		reloadNeeded: false
	};
	const outbox = {
		status: {
			subscribe(run: (s: OutboxStatus) => void) {
				run(sheetStatus);
				return () => {};
			}
		},
		retryStuck: async () => {}
	} as unknown as Outbox;
	const store = {
		entries: async () => ENTRIES,
		discard: async () => 0
	} as unknown as Store;

	let open = $state(false);
</script>

<svelte:head><title>Sync components · {appName}</title></svelte:head>

<PageHeader title="Sync components" description="Where changes saved on a device are." />

<div class="flex max-w-180 flex-col gap-4.5">
	{#if only === null || only === 'statuses'}
		<section aria-labelledby="statuses" class="flex flex-col gap-3">
			<h2 id="statuses" class="text-(length:--font-size-section) font-heading">Sync status</h2>
			<ul class="flex flex-col items-start gap-2">
				{#each STATUSES as s, i (i)}
					<li>
						<SyncStatus status={s.status} href="/reference/sync" deferSignIn={s.deferSignIn} />
					</li>
				{/each}
			</ul>
		</section>
	{/if}

	{#if only === null || only === 'sheet'}
		<section aria-labelledby="sheet" class="flex flex-col gap-3">
			<h2 id="sheet" class="text-(length:--font-size-section) font-heading">Sync sheet</h2>
			<div>
				<Button variant="outline" onclick={() => (open = true)}>Open the sync sheet</Button>
			</div>
		</section>
		<SyncSheet
			bind:open
			{outbox}
			{store}
			names={NAMES}
			refusals={REFUSALS}
			unsent={UNSENT}
			updateReady
			onUpdate={() => {}}
		/>
	{/if}
</div>
