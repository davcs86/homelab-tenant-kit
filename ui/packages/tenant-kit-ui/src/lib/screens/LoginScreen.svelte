<script lang="ts" module>
	import type { Snippet } from 'svelte';

	export type LoginScreenProps = {
		appName: string;
		error?: string;
		/** The password was not the problem (no connection, too many attempts), so an `error` leaves it as typed. */
		keepPassword?: boolean;
		/** The server's refusal of a field, shown under it as the screen's own are; a new object replaces them. */
		fieldErrors?: { username?: string; password?: string };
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
		/** Where the single sign-on button posts without JavaScript; without it the button needs JavaScript (`onSso`). */
		ssoAction?: string;
		/** The first field's label, and its name in the kit's sentences, where that is no username: "Email" (v1.8). */
		usernameLabel?: string;
		/** The app's own controls of the password form, between the password and Sign in: "Remember me" (v1.8). */
		options?: Snippet;
		/** The app's own controls of the single sign-on form, over its button; they post with `ssoAction` (v1.8). */
		ssoOptions?: Snippet;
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
	import { SENTENCES } from '../sentences.js';

	// The design system's standalone page (DESIGN §3.4): a centred card, 24 px down and 20 px in, with a 52 px
	// primary. Each form posts without JavaScript; with it, the callbacks report instead.
	let {
		appName,
		error,
		keepPassword = false,
		fieldErrors,
		busy = false,
		ssoAvailable = false,
		passwordAvailable = true,
		onSubmit,
		onSso,
		username: initialUsername,
		action,
		ssoAction,
		usernameLabel = 'Username',
		options,
		ssoOptions
	}: LoginScreenProps = $props();

	const BLANK_USERNAME = 'Enter your username';
	/** The label inside a sentence: "email", "employee ID". */
	const word = $derived(usernameLabel.replace(/^\p{Lu}(?!\p{Lu})/u, (c) => c.toLowerCase()));
	/** The kit's own two sentences about the first field name it by its label; a sentence of the app's stays. */
	const named = (text: string | undefined) =>
		text === BLANK_USERNAME || text === SENTENCES.wrongCredentials
			? text.replace('username', () => word)
			: text;

	let username = $state(untrack(() => initialUsername ?? ''));
	let password = $state('');
	let usernameInput = $state<HTMLInputElement | null>(null);
	let passwordInput = $state<HTMLInputElement | null>(null);

	// The server's refusals until the next submit, then the screen's own.
	let errors = $derived(fieldErrors ?? {});
	/** The last try was not sent: its messages stand alone, and the answer to the one before is over. */
	let unsent = $state(false);

	$effect(() => {
		(errors.username ? usernameInput : errors.password ? passwordInput : null)?.focus();
	});

	// A wrong password keeps the username and clears the password, so the next try starts from it.
	$effect(() => {
		if (error && !keepPassword) password = '';
	});

	function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		errors = {
			username: username ? undefined : BLANK_USERNAME,
			password: password ? undefined : 'Enter your password'
		};
		unsent = Boolean(errors.username || errors.password);
		if (unsent) return;
		onSubmit({ username, password });
	}

	function sso(event: SubmitEvent) {
		if (onSso || busy) event.preventDefault();
		if (!busy) onSso?.();
	}
</script>

{#snippet ssoButton()}
	<Button
		type={ssoAction ? 'submit' : 'button'}
		size="xl"
		variant={passwordAvailable ? 'outline' : 'default'}
		class="w-full"
		aria-busy={busy}
		aria-disabled={busy}
		onclick={ssoAction ? undefined : () => busy || onSso?.()}
	>
		{#if busy && !passwordAvailable}<Spinner label="Signing in" />{/if}
		Sign in with single sign-on
	</Button>
{/snippet}

<main class="flex min-h-dvh items-center justify-center bg-background px-5 py-6 text-foreground">
	<Card.Root class="w-full max-w-100">
		<Card.Header>
			<Card.Title level={1}>{appName}</Card.Title>
			<Card.Description>Sign in to continue</Card.Description>
		</Card.Header>
		<Card.Content class="flex flex-col gap-3.5">
			{#if error && !unsent}
				<Alert.Root variant="destructive">
					<Alert.Description>{named(error)}</Alert.Description>
				</Alert.Root>
			{/if}
			{#if passwordAvailable}
				<form
					method="POST"
					{action}
					novalidate
					class="flex flex-col gap-3.5"
					onsubmit={submit}
					aria-busy={busy}
				>
					<Field label={usernameLabel} error={named(errors.username)}>
						{#snippet children(control)}
							<Input
								{...control}
								bind:ref={usernameInput}
								name="username"
								autocomplete="username"
								autocapitalize="none"
								spellcheck={false}
								bind:value={username}
							/>
						{/snippet}
					</Field>
					<Field label="Password" error={errors.password}>
						{#snippet children(control)}
							<Input
								{...control}
								bind:ref={passwordInput}
								name="password"
								type="password"
								autocomplete="current-password"
								bind:value={password}
							/>
						{/snippet}
					</Field>
					{#if options}{@render options()}{/if}
					<Button type="submit" size="xl" class="w-full" aria-busy={busy} aria-disabled={busy}>
						{#if busy}<Spinner label="Signing in" />{/if}
						Sign in
					</Button>
				</form>
			{/if}
			{#if ssoAvailable && (onSso || ssoAction)}
				{#if ssoAction}
					<form method="POST" action={ssoAction} class="flex flex-col gap-3.5" onsubmit={sso}>
						{#if ssoOptions}{@render ssoOptions()}{/if}
						{@render ssoButton()}
					</form>
				{:else}
					{#if ssoOptions}{@render ssoOptions()}{/if}
					{@render ssoButton()}
				{/if}
			{/if}
		</Card.Content>
	</Card.Root>
</main>
