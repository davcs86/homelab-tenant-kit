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
	import { enhance } from '$app/forms';
	import { tick, untrack } from 'svelte';
	import { ago } from '../ago.js';
	import * as Alert from '../components/alert/index.js';
	import * as AlertDialog from '../components/alert-dialog/index.js';
	import { Badge } from '../components/badge/index.js';
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { FormActions } from '../components/form-actions/index.js';
	import * as RowList from '../components/row-list/index.js';
	import { toast } from '../components/toaster/toast.js';
	import FailureAlert from './FailureAlert.svelte';
	import { once } from './once.js';
	import { awayFailure, saveFailure, type SaveFailure } from './save-failure.js';

	// The kit's account section of signed-in devices: it posts to the actions of the generated lib/devices-section.ts.
	let { data, form }: DevicesSectionProps = $props();

	type Device = NonNullable<typeof data.devices>[number];

	const others = $derived((data.devices ?? []).filter((d) => !d.current).length);
	const nameOf = (d: Device) => d.label || (d.current ? 'This device' : 'Another device');
	const seen = (d: Device) =>
		d.lastSeenAt === d.createdAt
			? `Signed in ${ago(d.createdAt)}`
			: `Last active ${ago(d.lastSeenAt)}`;
	const saidOf = (device: string | true) =>
		device === true ? 'Signed out of all other devices' : `Signed out ${device}`;

	// What a post without JavaScript came back with; with JavaScript a toast or `failure` says it.
	const answer = untrack(() => form);

	let list = $state<HTMLUListElement | null>(null);
	/** The number of devices that the open question is about. */
	let asking = $state<number>();
	let failure = $state.raw<string | SaveFailure | undefined>(answer?.message);

	/** Sends one of the forms: `device` is the one it signs out, or true for all others. */
	const signOut = (device: string | true) =>
		once(() => {
			const online = navigator.onLine;
			failure = undefined;
			return async ({ result, update }) => {
				if (awayFailure(result, online)) {
					failure =
						result.type === 'failure'
							? (result.data?.message as string | undefined)
							: saveFailure(result, online);
					return;
				}
				toast(saidOf(device));
				await update();
				asking = undefined;
				await tick();
				// The button went with its row.
				if (document.activeElement === document.body) list?.focus();
			};
		});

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
	<p class="text-(length:--font-size-secondary) text-muted-foreground">
		Each row is a device or browser where you’re signed in. Signing one out ends that session only.
	</p>
	{#if answer?.signedOut}
		<Alert.Root>
			<Alert.Description>{saidOf(answer.signedOut)}</Alert.Description>
		</Alert.Root>
	{/if}
	{#if asking === undefined}{@render failed()}{/if}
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
		<RowList.Root
			bind:ref={list}
			tabindex={-1}
			aria-label="Signed-in devices"
			class="rounded-none border-x-0 border-b-0 px-0 outline-none"
		>
			{#each data.devices as d (d.id)}
				<RowList.Row title={nameOf(d)}>
					{#snippet detail()}{d.current ? 'Active now' : seen(d)}{/snippet}
					{#if d.current}
						<Badge>This device</Badge>
					{:else}
						<form
							method="POST"
							action="?/devices.signout"
							class="contents"
							use:enhance={signOut(nameOf(d))}
						>
							<input type="hidden" name="id" value={d.id} />
							<input type="hidden" name="name" value={nameOf(d)} />
							<Button
								type="submit"
								variant="outline"
								size="sm"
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
					failure = undefined;
					asking = others;
				}}
			>
				<Button
					type="submit"
					variant="outline"
					class="max-w-full text-center whitespace-normal"
					aria-haspopup="dialog"
				>
					Sign out all other devices
				</Button>
			</form>
		{/if}
	{/if}
</div>

<AlertDialog.Root
	open={asking !== undefined}
	onOpenChange={(open) => {
		if (!open) asking = failure = undefined;
	}}
>
	{#if asking !== undefined}
		<AlertDialog.Content>
			<AlertDialog.Header>
				<AlertDialog.Title>{TITLE}</AlertDialog.Title>
				<AlertDialog.Description>{consequence(asking)}</AlertDialog.Description>
			</AlertDialog.Header>
			{@render failed()}
			<AlertDialog.Footer>
				<form
					method="POST"
					action="?/devices.signout_others"
					class="contents"
					use:enhance={signOut(true)}
				>
					<input type="hidden" name="confirmed" value="yes" />
					<Button type="submit" variant="destructive">{answerWord(asking)}</Button>
				</form>
				<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			</AlertDialog.Footer>
		</AlertDialog.Content>
	{/if}
</AlertDialog.Root>
