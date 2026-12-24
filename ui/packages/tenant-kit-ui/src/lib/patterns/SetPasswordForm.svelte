<script lang="ts">
	import type { SubmitFunction } from '$app/forms';
	import { enhance as enhanceForm } from '$app/forms';
	import * as Alert from '../components/alert/index.js';
	import { Button } from '../components/button/index.js';
	import { Field } from '../components/field/index.js';
	import { FormActions } from '../components/form-actions/index.js';
	import { FormErrorSummary } from '../components/form-error-summary/index.js';
	import { Input } from '../components/input/index.js';
	import { Spinner } from '../components/spinner/index.js';
	import FormCancel from './FormCancel.svelte';
	import { MIN_PASSWORD_LENGTH, passwordProblems, type PasswordProblem } from './password.js';

	// A new password and its confirmation (P7). It posts `password` and `confirm` to `action` without JavaScript;
	// with it, a blank, short or mismatched password is refused here, in the same sentences, before `enhance` runs.
	let {
		action,
		minLength = MIN_PASSWORD_LENGTH,
		busy = false,
		error,
		errors: refusals = [],
		labels = {},
		cancel,
		enhance
	}: {
		action: string;
		minLength?: number;
		busy?: boolean;
		/** The server's refusal, shown above the fields. */
		error?: string;
		/** The server's refusal of a field (`passwordProblems`), shown under it as the form's own are; a new array replaces them. */
		errors?: PasswordProblem[];
		labels?: { new?: string; confirm?: string; submit?: string };
		/** Where Cancel leads (`FormCancel`); without it the submit button stands alone. */
		cancel?: string;
		/** The page's submit function (`savedAs`, say); without it the form posts natively. */
		enhance?: SubmitFunction;
	} = $props();

	const uid = $props.id();
	let password = $state('');
	let confirm = $state('');
	let problems = $derived(refusals);

	const refused = () => (problems = passwordProblems(password, confirm, minLength)).length > 0;
	const message = (field: PasswordProblem['field']) =>
		problems.find((problem) => problem.field === field)?.message;
	const errors = $derived(
		problems.map(({ field, message }) => ({ field: `${uid}-${field}`, message }))
	);

	function enhanced(form: HTMLFormElement, submit: SubmitFunction | undefined) {
		if (!submit) return;
		return enhanceForm(form, (input) => (busy || refused() ? input.cancel() : submit(input)));
	}
</script>

<form
	method="POST"
	{action}
	novalidate
	aria-busy={busy}
	class="flex flex-col gap-3.5"
	onsubmit={(e) => {
		if (busy || refused()) e.preventDefault();
	}}
	use:enhanced={enhance}
>
	{#if error}
		<Alert.Root variant="destructive">
			<Alert.Description>{error}</Alert.Description>
		</Alert.Root>
	{/if}
	<FormErrorSummary {errors} />
	<!-- The hint steps aside for the message, which says the same rule. -->
	<Field
		id="{uid}-password"
		label={labels.new ?? 'New password'}
		hint={message('password') ? undefined : `At least ${minLength} characters`}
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
	<Field
		id="{uid}-confirm"
		label={labels.confirm ?? 'Repeat the password'}
		error={message('confirm')}
	>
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
	<FormActions>
		<Button type="submit" size={cancel ? 'lg' : 'xl'} aria-busy={busy} aria-disabled={busy}>
			{#if busy}<Spinner label="Saving" />{/if}
			{labels.submit ?? 'Set password'}
		</Button>
		{#if cancel}<FormCancel href={cancel} />{/if}
	</FormActions>
</form>
