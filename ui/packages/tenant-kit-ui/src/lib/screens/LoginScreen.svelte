<script lang="ts" module>
	export type LoginScreenProps = {
		appName: string;
		error?: string;
		busy?: boolean;
		ssoAvailable?: boolean;
		/** Off when people sign in through the provider only: the password form is not shown. */
		passwordAvailable?: boolean;
		onSubmit: (credentials: { username: string; password: string }) => void;
		onSso?: () => void;
		/** The username the form starts with: the one a refused sign-in sent, so it is kept. */
		username?: string;
		/** Where the password form posts without JavaScript (`username`, `password`); the page itself by default. */
		action?: string;
		/** Where the SSO button posts without JavaScript; without it the button needs JavaScript (`onSso`). */
		ssoAction?: string;
	};
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import * as Alert from '../components/alert/index.js';
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { Field } from '../components/field/index.js';
	import { Input } from '../components/input/index.js';
	import { Spinner } from '../components/spinner/index.js';

	// The design system's standalone page (DESIGN §3.4): a centred card, 24 px down and 20 px in, with a 52 px
	// primary. Each form posts without JavaScript; with it, the callbacks report instead.
	let {
		appName,
		error,
		busy = false,
		ssoAvailable = false,
		passwordAvailable = true,
		onSubmit,
		onSso,
		username: initialUsername,
		action,
		ssoAction
	}: LoginScreenProps = $props();

	let username = $state(untrack(() => initialUsername ?? ''));
	let password = $state('');

	// A refused sign-in keeps the username and clears the password, so the next try starts from it.
	$effect(() => {
		if (error) password = '';
	});

	function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		onSubmit({ username, password });
	}

	function sso(event: SubmitEvent) {
		if (!onSso) return;
		event.preventDefault();
		if (!busy) onSso();
	}
</script>

{#snippet ssoButton()}
	<Button
		type={ssoAction ? 'submit' : 'button'}
		size="xl"
		variant={passwordAvailable ? 'outline' : 'default'}
		class="w-full"
		disabled={busy}
		onclick={ssoAction ? undefined : () => onSso?.()}
	>
		{#if busy && !passwordAvailable}<Spinner label="Signing in" />{/if}
		Sign in with SSO
	</Button>
{/snippet}

<main class="flex min-h-dvh items-center justify-center bg-background px-5 py-6 text-foreground">
	<Card.Root class="w-full max-w-100">
		<Card.Header>
			<Card.Title level={1}>{appName}</Card.Title>
			<Card.Description>Sign in to continue</Card.Description>
		</Card.Header>
		<Card.Content class="flex flex-col gap-3.5">
			{#if error}
				<Alert.Root variant="destructive">
					<Alert.Description>{error}</Alert.Description>
				</Alert.Root>
			{/if}
			{#if passwordAvailable}
				<form
					method="POST"
					{action}
					class="flex flex-col gap-3.5"
					onsubmit={submit}
					aria-busy={busy}
				>
					<Field label="Username">
						{#snippet children(control)}
							<Input
								{...control}
								name="username"
								autocomplete="username"
								autocapitalize="none"
								spellcheck={false}
								required
								bind:value={username}
							/>
						{/snippet}
					</Field>
					<Field label="Password">
						{#snippet children(control)}
							<Input
								{...control}
								name="password"
								type="password"
								autocomplete="current-password"
								required
								bind:value={password}
							/>
						{/snippet}
					</Field>
					<Button type="submit" size="xl" class="w-full" disabled={busy}>
						{#if busy}<Spinner label="Signing in" />{/if}
						Sign in
					</Button>
				</form>
			{/if}
			{#if ssoAvailable && (onSso || ssoAction)}
				{#if ssoAction}
					<form method="POST" action={ssoAction} class="flex flex-col" onsubmit={sso}>
						{@render ssoButton()}
					</form>
				{:else}
					{@render ssoButton()}
				{/if}
			{/if}
		</Card.Content>
	</Card.Root>
</main>
