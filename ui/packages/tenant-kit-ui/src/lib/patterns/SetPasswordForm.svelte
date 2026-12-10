<script lang="ts">
	import type { SubmitFunction } from '$app/forms';
	import { enhance as enhanceForm } from '$app/forms';
	import * as Alert from '../components/alert/index.js';
	import { Button } from '../components/button/index.js';
	import { Field } from '../components/field/index.js';
	import { Input } from '../components/input/index.js';
	import { Spinner } from '../components/spinner/index.js';
	import { MIN_PASSWORD_LENGTH, passwordProblem, type PasswordProblem } from './password.js';

	// A new password and its confirmation (P7). It posts `password` and `confirm` to `action` without JavaScript;
	// with it, a blank, short or mismatched password is refused here, in the same sentences, before `enhance` runs.
	let {
		action,
		minLength = MIN_PASSWORD_LENGTH,
		busy = false,
		error,
		labels = {},
		enhance
	}: {
		action: string;
		minLength?: number;
		busy?: boolean;
		/** The server's refusal, shown above the fields. */
		error?: string;
		labels?: { new?: string; confirm?: string };
		/** The page's submit function (`savedAs`, say); without it the form posts natively. */
		enhance?: SubmitFunction;
	} = $props();

	let password = $state('');
	let confirm = $state('');
	let problem = $state<PasswordProblem | null>(null);

	const refused = () => (problem = passwordProblem(password, confirm, minLength)) !== null;
	const message = (field: PasswordProblem['field']) =>
		problem?.field === field ? problem.message : undefined;

	function enhanced(form: HTMLFormElement, submit: SubmitFunction | undefined) {
		if (!submit) return;
		return enhanceForm(form, (input) => (refused() ? input.cancel() : submit(input)));
	}
</script>

<form
	method="POST"
	{action}
	novalidate
	aria-busy={busy}
	class="flex flex-col gap-3.5"
	onsubmit={(e) => {
		if (refused()) e.preventDefault();
	}}
	use:enhanced={enhance}
>
	{#if error}
		<Alert.Root variant="destructive">
			<Alert.Description>{error}</Alert.Description>
		</Alert.Root>
	{/if}
	<Field
		label={labels.new ?? 'New password'}
		hint="At least {minLength} characters"
		error={message('password')}
	>
		{#snippet children(control)}
			<Input
				{...control}
				name="password"
				type="password"
				autocomplete="new-password"
				bind:value={password}
			/>
		{/snippet}
	</Field>
	<Field label={labels.confirm ?? 'Confirm password'} error={message('confirm')}>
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
	<Button type="submit" size="xl" disabled={busy}>
		{#if busy}<Spinner label="Saving" />{/if}
		Set password
	</Button>
</form>
