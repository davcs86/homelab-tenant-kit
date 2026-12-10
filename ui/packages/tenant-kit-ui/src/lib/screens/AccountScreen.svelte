<script lang="ts" module>
	export type AccountScreenProps = {
		user: { username: string; roles: string[] };
		error?: string;
		saved?: boolean;
		busy?: boolean;
		onChangePassword: (change: { current: string; next: string }) => void;
		/** Off when the person has no password here: the password section is not shown. */
		passwordChange?: boolean;
		/** Shows the section that links this account to single sign-on; onLinkSso starts it. */
		ssoLinkAvailable?: boolean;
		ssoLinkBusy?: boolean;
		/** The link just succeeded. */
		ssoLinked?: boolean;
		ssoLinkError?: string;
		onLinkSso?: () => void;
		/** Where Change password posts without JavaScript (`current`, `next`, `confirm`); the page itself by default. */
		action?: string;
		/** Where Link single sign-on posts without JavaScript. */
		ssoLinkAction?: string;
	};
</script>

<script lang="ts">
	import * as Alert from '../components/alert/index.js';
	import { Badge } from '../components/badge/index.js';
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { Field } from '../components/field/index.js';
	import { Input } from '../components/input/index.js';
	import { PageHeader } from '../components/page-header/index.js';
	import { Spinner } from '../components/spinner/index.js';
	import SsoSection from '../patterns/SsoSection.svelte';

	// A settings page (DESIGN §4.2): its sections edit in place, so Change password is a section here, not a sheet.
	let {
		user,
		error,
		saved = false,
		busy = false,
		onChangePassword,
		passwordChange = true,
		ssoLinkAvailable = false,
		ssoLinkBusy = false,
		ssoLinked = false,
		ssoLinkError,
		onLinkSso,
		action,
		ssoLinkAction
	}: AccountScreenProps = $props();

	const MISMATCH = 'The two new passwords do not match.';

	let current = $state('');
	let next = $state('');
	let confirm = $state('');
	let mismatch = $state(false);

	// A saved change clears the form, so the passwords do not linger in the page.
	$effect(() => {
		if (saved) current = next = confirm = '';
	});

	function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		mismatch = next !== confirm;
		if (mismatch) return;
		onChangePassword({ current, next });
	}
</script>

<section class="flex flex-col gap-4">
	<PageHeader title="Account" description="Signed in as {user.username}" rule />
	<Card.Root class="max-w-md">
		<Card.Header>
			<Card.Title>Roles</Card.Title>
		</Card.Header>
		<Card.Content>
			{#if user.roles.length > 0}
				<ul class="flex flex-wrap gap-2" aria-label="Roles">
					{#each user.roles as role (role)}
						<li><Badge variant="secondary">{role}</Badge></li>
					{/each}
				</ul>
			{:else}
				<p class="text-muted-foreground">No roles</p>
			{/if}
		</Card.Content>
	</Card.Root>
	<SsoSection
		{ssoLinkAvailable}
		{ssoLinkBusy}
		{ssoLinked}
		{ssoLinkError}
		{onLinkSso}
		{ssoLinkAction}
	/>
	{#if passwordChange}
		<Card.Root class="max-w-md">
			<Card.Header>
				<Card.Title>Change password</Card.Title>
			</Card.Header>
			<Card.Content class="flex flex-col gap-3.5">
				{#if saved}
					<Alert.Root>
						<Alert.Description>Your password has been changed.</Alert.Description>
					</Alert.Root>
				{/if}
				{#if error}
					<Alert.Root variant="destructive">
						<Alert.Description>{error}</Alert.Description>
					</Alert.Root>
				{/if}
				<form
					method="POST"
					{action}
					class="flex flex-col gap-3.5"
					onsubmit={submit}
					aria-busy={busy}
				>
					<!-- Lets password managers file the new password under the right account. -->
					<input
						type="text"
						name="username"
						autocomplete="username"
						value={user.username}
						readonly
						hidden
					/>
					<Field label="Current password">
						{#snippet children(control)}
							<Input
								{...control}
								name="current"
								type="password"
								autocomplete="current-password"
								required
								bind:value={current}
							/>
						{/snippet}
					</Field>
					<Field label="New password">
						{#snippet children(control)}
							<Input
								{...control}
								name="next"
								type="password"
								autocomplete="new-password"
								required
								bind:value={next}
							/>
						{/snippet}
					</Field>
					<Field label="Repeat the new password" error={mismatch ? MISMATCH : undefined}>
						{#snippet children(control)}
							<Input
								{...control}
								name="confirm"
								type="password"
								autocomplete="new-password"
								required
								bind:value={confirm}
							/>
						{/snippet}
					</Field>
					<Button type="submit" class="self-start" disabled={busy}>
						{#if busy}<Spinner label="Saving" />{/if}
						Change password
					</Button>
				</form>
			</Card.Content>
		</Card.Root>
	{/if}
</section>
