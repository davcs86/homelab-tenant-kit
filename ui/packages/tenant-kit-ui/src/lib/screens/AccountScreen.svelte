<script lang="ts" module>
	import type { Snippet } from 'svelte';
	import type { SaveFailure } from '../patterns/save-failure.js';

	export type AccountScreenProps = {
		user: { username: string; roles: string[] };
		/** A refusal, or what `saveFailure` returned, which is shown with the step it offers. */
		error?: string | SaveFailure;
		/** The server's refusal of a field, shown under it as the screen's own are; a new object replaces them. */
		fieldErrors?: { current?: string; next?: string; confirm?: string };
		/** The change went through: a toast when it turns true, a line in the page that came back with it. */
		saved?: boolean;
		busy?: boolean;
		onChangePassword: (change: { current: string; next: string }) => void;
		/** Off when the person has no password here: the password section is not shown. */
		passwordChange?: boolean;
		/** Shows the section that links this account to single sign-on; onLinkSso starts it. */
		ssoLinkAvailable?: boolean;
		ssoLinkBusy?: boolean;
		/** @deprecated Give `ssoAccountLinked`, which stays true to the account; the section then says the same. */
		ssoLinked?: boolean;
		/** The account is linked, now or since an earlier visit: the section says so and offers no link. */
		ssoAccountLinked?: boolean;
		ssoLinkError?: string;
		onLinkSso?: () => void;
		/** Where Change password posts without JavaScript (`current`, `next`, `confirm`); the page itself by default. */
		action?: string;
		/** Where Link single sign-on posts without JavaScript. */
		ssoLinkAction?: string;
		/** The app's own sections, after the screen's: `main` in the left column, `aside` in the right one. */
		main?: Snippet;
		aside?: Snippet;
	};
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import * as Alert from '../components/alert/index.js';
	import { Badge } from '../components/badge/index.js';
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { Field } from '../components/field/index.js';
	import { FormErrorSummary } from '../components/form-error-summary/index.js';
	import { Input } from '../components/input/index.js';
	import * as Page from '../components/page/index.js';
	import { PageHeader } from '../components/page-header/index.js';
	import { Spinner } from '../components/spinner/index.js';
	import { toast } from '../components/toaster/toast.js';
	import FormFailure from '../patterns/FormFailure.svelte';
	import { MIN_PASSWORD_LENGTH, passwordProblems } from '../patterns/password.js';
	import SsoSection from '../patterns/SsoSection.svelte';

	// A settings page (DESIGN §4.2): its sections edit in place, so Change password is a section here, not a sheet.
	let {
		user,
		error,
		fieldErrors,
		saved = false,
		busy = false,
		onChangePassword,
		passwordChange = true,
		ssoLinkAvailable = false,
		ssoLinkBusy = false,
		ssoLinked = false,
		ssoAccountLinked = false,
		ssoLinkError,
		onLinkSso,
		action,
		ssoLinkAction,
		main,
		aside
	}: AccountScreenProps = $props();

	let current = $state('');
	let next = $state('');
	let confirm = $state('');

	// The server's refusals until the next submit, then the screen's own.
	let errors = $derived(fieldErrors ?? {});

	const uid = $props.id();
	const FIELDS = ['current', 'next', 'confirm'] as const;
	const id = (field: (typeof FIELDS)[number]) => `${uid}-${field}`;
	const refused = $derived(
		FIELDS.flatMap((field) => (errors[field] ? [{ field: id(field), message: errors[field] }] : []))
	);

	// Without JavaScript the page comes back saved, and says so in place of the toast.
	let savedLine = $state(untrack(() => saved));

	// A saved change clears the form, so the passwords do not linger in the page.
	$effect(() => {
		if (!saved) {
			savedLine = false;
			return;
		}
		current = next = confirm = '';
		untrack(() => {
			if (savedLine) return;
			toast('Password changed');
		});
	});

	// The failure sticks to the top of the page, seen from the button at the end of the form.
	let failure = $state<ReturnType<typeof FormFailure>>();
	let scroller = $state<HTMLElement | null>(null);
	const firstError = untrack(() => error);
	$effect(() => {
		scroller = document.documentElement;
		const next = error;
		// The alert is drawn at once, which an effect must not do.
		if (next !== firstError) queueMicrotask(() => failure?.show(next ?? null));
	});

	function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		failure?.submitted(event);
		const problems = passwordProblems(next, confirm);
		errors = {
			current: current ? undefined : 'Enter your password',
			next: problems.find((p) => p.field === 'password')?.message,
			confirm: problems.find((p) => p.field === 'confirm')?.message
		};
		if (refused.length > 0) return;
		onChangePassword({ current, next });
	}
</script>

<Page.Root width="form">
	<PageHeader title="Account" description="Signed in as {user.username}" rule />
	<Page.Main>
		<Card.Root>
			<Card.Header>
				<Card.Title>Roles</Card.Title>
			</Card.Header>
			<Card.Content>
				{#if user.roles.length > 0}
					<ul class="flex flex-wrap gap-2" aria-label="Roles">
						{#each user.roles as role (role)}
							<li>
								<Badge
									variant="secondary"
									class="h-auto min-h-6 max-w-full py-px wrap-anywhere whitespace-normal"
								>
									{role}
								</Badge>
							</li>
						{/each}
					</ul>
				{:else}
					<p class="text-muted-foreground">No roles</p>
				{/if}
			</Card.Content>
		</Card.Root>
		{#if passwordChange}
			<Card.Root>
				<Card.Header>
					<Card.Title>Change password</Card.Title>
				</Card.Header>
				<Card.Content class="flex flex-col gap-3.5">
					{#if savedLine}
						<Alert.Root>
							<Alert.Description>Your password has been changed.</Alert.Description>
						</Alert.Root>
					{/if}
					<FormFailure bind:this={failure} {scroller} first={firstError} class="top-0" />
					<form
						method="POST"
						{action}
						novalidate
						class="flex flex-col gap-3.5"
						onsubmit={submit}
						aria-busy={busy}
					>
						<FormErrorSummary errors={refused} />
						<!-- Lets password managers file the new password under the right account. -->
						<input
							type="text"
							name="username"
							autocomplete="username"
							value={user.username}
							readonly
							hidden
						/>
						<Field label="Current password" id={id('current')} error={errors.current}>
							{#snippet children(control)}
								<Input
									{...control}
									name="current"
									type="password"
									autocomplete="current-password"
									bind:value={current}
								/>
							{/snippet}
						</Field>
						<!-- The hint steps aside for the message, which says the same rule. -->
						<Field
							label="New password"
							id={id('next')}
							hint={errors.next ? undefined : `At least ${MIN_PASSWORD_LENGTH} characters`}
							error={errors.next}
						>
							{#snippet children(control)}
								<Input
									{...control}
									name="next"
									type="password"
									autocomplete="new-password"
									bind:value={next}
								/>
							{/snippet}
						</Field>
						<Field label="Repeat the new password" id={id('confirm')} error={errors.confirm}>
							{#snippet children(control)}
								<Input
									{...control}
									name="confirm"
									type="password"
									autocomplete="new-password"
									bind:value={confirm}
								/>
							{/snippet}
						</Field>
						<Button
							type="submit"
							class="max-w-full self-start text-center whitespace-normal"
							aria-busy={busy}
							aria-disabled={busy}
						>
							{#if busy}<Spinner label="Saving" />{/if}
							Change password
						</Button>
					</form>
				</Card.Content>
			</Card.Root>
		{/if}
		{@render main?.()}
	</Page.Main>
	<Page.Aside>
		<SsoSection
			{ssoLinkAvailable}
			{ssoLinkBusy}
			{ssoLinked}
			{ssoAccountLinked}
			{ssoLinkError}
			{onLinkSso}
			{ssoLinkAction}
		/>
		{@render aside?.()}
	</Page.Aside>
</Page.Root>
