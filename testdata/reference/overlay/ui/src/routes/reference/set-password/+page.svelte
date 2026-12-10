<script lang="ts">
	import { page } from '$app/state';
	import { Alert, Card, SetPasswordForm } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../lib/app.js';

	// Set a password, outside the shell (DESIGN §3.4): a centred card, 24 px down and 20 px in. ?app= shows another
	// app name: the palette proof's, the name its product's baselines show (testdata/reference/README.md).
	let { form } = $props();
	const shownName = $derived(page.url.searchParams.get('app') || appName);
</script>

<svelte:head><title>Set a password · {shownName}</title></svelte:head>

<main class="flex min-h-dvh items-center justify-center bg-background px-5 py-6 text-foreground">
	<Card.Root class="w-full max-w-100">
		<Card.Header>
			<Card.Title level={1}>Set a password</Card.Title>
			<Card.Description>Choose the password you will sign in to {shownName} with.</Card.Description>
		</Card.Header>
		<Card.Content class="flex flex-col gap-3.5">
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
		</Card.Content>
	</Card.Root>
</main>
