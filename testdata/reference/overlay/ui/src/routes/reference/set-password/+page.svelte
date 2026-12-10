<script lang="ts">
	import { page } from '$app/state';
	import { Alert, Card, Field, Input, PageHeader, SetPasswordForm } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../lib/app.js';

	// Set a password, outside the shell (DESIGN §3.4): a centred card, 24 px down and 20 px in. ?app= is the palette
	// proof's (testdata/reference/README.md): it shows that app name, in the layout of its product's page (the app
	// name and the heading above the card, the account's username read-only in it), with the kit's own minimum.
	let { data, form } = $props();
	const proofName = $derived(page.url.searchParams.get('app'));
	const shownName = $derived(proofName || appName);
</script>

<svelte:head><title>Set a password · {shownName}</title></svelte:head>

{#snippet passwordForm()}
	{#if form && 'set' in form}
		<Alert.Root><Alert.Description>Your password is set.</Alert.Description></Alert.Root>
	{/if}
	<SetPasswordForm
		action="?"
		error={form && 'message' in form ? form.message : undefined}
		enhance={() =>
			({ update }) =>
				update()}
	/>
{/snippet}

<main class="flex min-h-dvh items-center justify-center bg-background px-5 py-6 text-foreground">
	{#if proofName}
		<div class="flex w-full max-w-100 flex-col">
			<p class="pb-3 font-heading">{proofName}</p>
			<PageHeader
				title="Set your password"
				description="Choose a password to finish setting up your account."
				class="pb-4"
			/>
			<Card.Root>
				<Card.Content class="flex flex-col gap-3.5">
					<Field label="Username">
						{#snippet children(control)}
							<Input
								{...control}
								name="username"
								autocomplete="username"
								readonly
								value={data.username}
							/>
						{/snippet}
					</Field>
					{@render passwordForm()}
				</Card.Content>
			</Card.Root>
		</div>
	{:else}
		<Card.Root class="w-full max-w-100">
			<Card.Header>
				<Card.Title level={1}>Set a password</Card.Title>
				<Card.Description>Choose the password you will sign in to {appName} with.</Card.Description>
			</Card.Header>
			<Card.Content class="flex flex-col gap-3.5">
				{@render passwordForm()}
			</Card.Content>
		</Card.Root>
	{/if}
</main>
