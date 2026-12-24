<script lang="ts" module>
	export type DevicesSectionProps = {
		/** The person's sessions, or null when they cannot be listed; `createdAt` and `lastSeenAt` are ISO 8601. */
		data: {
			devices:
				| { id: string; label: string; current: boolean; createdAt: string; lastSeenAt: string }[]
				| null;
		};
		/** An action's answer without JavaScript: the device signed out (true: all others), or the question to ask. */
		form?: { signedOut?: string | true; confirm?: boolean; message?: string } | null;
	};
</script>

<script lang="ts">
	import { onDestroy, untrack } from 'svelte';
	import { ago } from '../ago.js';
	import * as Alert from '../components/alert/index.js';
	import * as AlertDialog from '../components/alert-dialog/index.js';
	import { Badge } from '../components/badge/index.js';
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { dropSecondTap } from '../components/alert-dialog/double-tap.js';
	import { FormActions } from '../components/form-actions/index.js';
	import * as RowList from '../components/row-list/index.js';
	import { toast } from '../components/toaster/toast.js';
	import { SENTENCES } from '../sentences.js';
	import FailureAlert from './FailureAlert.svelte';
	import { loadPage } from './load-again.js';
	import { postAction } from './post-action.js';
	import { saveFailure, type SaveFailure } from './save-failure.js';
	import { stillAt } from './still-at.js';

	// The kit's account section of signed-in devices: it posts to the actions of the generated lib/devices-section.ts.
	let { data, form }: DevicesSectionProps = $props();

	type Device = NonNullable<typeof data.devices>[number];

	/** This device first. */
	const devices = $derived(
		(data.devices ?? []).toSorted((a, b) => Number(b.current) - Number(a.current))
	);
	const others = $derived(devices.filter((d) => !d.current).length);
	const nameOf = (d: Device) => d.label || (d.current ? 'This device' : 'Another device');
	const seen = (d: Device) =>
		d.lastSeenAt === d.createdAt
			? `Signed in ${ago(d.createdAt)}`
			: `Last active ${ago(d.lastSeenAt)}`;
	const saidOf = (device: string | true) =>
		device === true ? 'Signed out of all other devices' : `Signed out ${device}`;

	// What a post without JavaScript came back with; with JavaScript a toast or `failure` says it.
	const answer = untrack(() => form);

	/** Whether the question is open; it goes with the last other device. */
	let asking = $state(false);
	const open = $derived(asking && others > 0);
	/** What is being signed out: one device, by its id, or true for all others; until the new list is there. */
	let ending = $state<string | true>();
	const busy = $derived(ending !== undefined);
	let failure = $state.raw<string | SaveFailure | undefined>(answer?.message);

	let left = false;
	onDestroy(() => (left = true));

	/** Signs `device` out, or with true all others. */
	async function signOut(device: Device | true) {
		if (busy) return;
		ending = device === true || device.id;
		failure = undefined;
		const online = navigator.onLine;
		const here = stillAt();
		const result = await (device === true
			? postAction('?/devices.signout_others', { confirmed: 'yes' })
			: postAction('?/devices.signout', { id: device.id, name: nameOf(device) }));
		const failed = saveFailure(result, online);
		let told: string | SaveFailure | undefined;
		// Nothing is being saved here.
		if (failed?.outcome === 'offline') told = SENTENCES.offline;
		else if (failed?.outcome === 'server-error') told = SENTENCES.serverError;
		else if (failed?.outcome === 'signed-out')
			told = { ...failed, title: '', sentence: SENTENCES.sessionEnded };
		else if (failed?.outcome === 'no-answer') told = failed;
		else if (failed) told = failed.offer ? { ...failed, title: '' } : failed.sentence;
		else if (result.type === 'failure')
			told = (result.data?.message as string | undefined) ?? SENTENCES.serverError;
		if (!told) {
			toast(saidOf(device === true || nameOf(device)));
			asking = false;
		} else if (!(await here()) || left) toast.failure(told);
		else failure = told;
		// Without an answer the list shows what is stored; of all others, some may be signed out by then.
		if (!left && (!told || failed?.outcome === 'no-answer' || device === true)) await loadPage();
		ending = undefined;
	}

	const uid = $props.id();
	const TITLE = 'Sign out all other devices?';
	const consequence = (n: number) =>
		`You’ll be signed out on ${n} other device${n === 1 ? '' : 's'}. This device stays signed in.`;
	const answerWord = (n: number) => `Sign out ${n} device${n === 1 ? '' : 's'}`;
</script>

{#snippet failed()}
	{#if typeof failure === 'object'}
		<FailureAlert {failure} />
	{:else if failure}
		<Alert.Root variant="destructive">
			<Alert.Description>{failure}</Alert.Description>
		</Alert.Root>
	{/if}
{/snippet}

<div data-slot="devices-section" class="flex flex-col gap-3">
	<!-- 4 px under the card's title, as a Card.Description. -->
	<p class="-mt-2 text-(length:--font-size-secondary) text-muted-foreground">
		Each row is a device or browser where you’re signed in. Signing one out ends that session only.
	</p>
	{#if answer?.signedOut}
		<Alert.Root>
			<Alert.Description>{saidOf(answer.signedOut)}</Alert.Description>
		</Alert.Root>
	{/if}
	{#if !open}{@render failed()}{/if}
	{#if data.devices === null}
		<Alert.Root>
			<Alert.Description>
				The signed-in devices cannot be listed right now. Try again soon.
			</Alert.Description>
		</Alert.Root>
	{:else}
		{#if answer?.confirm && others > 0}
			<Card.Root tier="summary" role="group" aria-labelledby="{uid}-confirm">
				<Card.Header>
					<Card.Title level={3} id="{uid}-confirm">{TITLE}</Card.Title>
					<Card.Description>{consequence(others)}</Card.Description>
				</Card.Header>
				<Card.Content>
					<form method="POST" action="?/devices.signout_others">
						<input type="hidden" name="confirmed" value="yes" />
						<FormActions>
							<Button type="submit" variant="destructive">{answerWord(others)}</Button>
							<Button href="?" variant="outline">Cancel</Button>
						</FormActions>
					</form>
				</Card.Content>
			</Card.Root>
		{/if}
		<!-- The next row comes under the finger when one goes. -->
		<RowList.Root
			aria-label="Signed-in devices"
			class="rounded-none border-x-0 border-b-0 px-0"
			onclickcapture={dropSecondTap}
		>
			{#each devices as d (d.id)}
				<RowList.Row title={nameOf(d)}>
					{#snippet detail()}{d.current ? 'Active now' : seen(d)}{/snippet}
					{#if d.current}
						<Badge>This device</Badge>
					{:else}
						<form
							method="POST"
							action="?/devices.signout"
							class="contents"
							onsubmit={(event) => {
								event.preventDefault();
								void signOut(d);
							}}
						>
							<input type="hidden" name="id" value={d.id} />
							<input type="hidden" name="name" value={nameOf(d)} />
							<Button
								type="submit"
								variant="outline"
								size="sm"
								aria-busy={ending === d.id}
								aria-disabled={busy}
								aria-label="Sign out {nameOf(d)}, {seen(d).charAt(0).toLowerCase()}{seen(d).slice(
									1
								)}"
							>
								Sign out
							</Button>
						</form>
					{/if}
				</RowList.Row>
			{/each}
		</RowList.Root>
		{#if others === 0}
			<p class="text-(length:--font-size-secondary) text-muted-foreground">
				No other devices are signed in.
			</p>
		{:else}
			<form
				method="POST"
				action="?/devices.signout_others"
				class="flex flex-col"
				onsubmit={(event) => {
					event.preventDefault();
					if (busy) return;
					failure = undefined;
					asking = true;
				}}
			>
				<Button
					type="submit"
					variant="outline"
					class="max-w-full text-center whitespace-normal"
					aria-disabled={busy}
					aria-haspopup="dialog"
				>
					Sign out all other devices
				</Button>
			</form>
		{/if}
	{/if}
</div>

<AlertDialog.Root
	{open}
	onOpenChange={(open) => {
		if (open) return;
		asking = false;
		failure = undefined;
	}}
>
	{#if open}
		<AlertDialog.Content>
			<AlertDialog.Header>
				<AlertDialog.Title>{TITLE}</AlertDialog.Title>
				<AlertDialog.Description>{consequence(others)}</AlertDialog.Description>
			</AlertDialog.Header>
			{@render failed()}
			<AlertDialog.Footer>
				<Button
					variant="destructive"
					aria-busy={ending === true}
					aria-disabled={busy}
					onclick={() => signOut(true)}
				>
					{answerWord(others)}
				</Button>
				<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			</AlertDialog.Footer>
		</AlertDialog.Content>
	{/if}
</AlertDialog.Root>
