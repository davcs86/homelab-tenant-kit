<script lang="ts" module>
	/** AccountScreen's single sign-on props, so the screen passes its own through. */
	export type SsoSectionProps = {
		/** Shows the section; onLinkSso starts the link. */
		ssoLinkAvailable?: boolean;
		ssoLinkBusy?: boolean;
		/** The link just succeeded. */
		ssoLinked?: boolean;
		ssoLinkError?: string;
		onLinkSso?: () => void;
		/** Where Link single sign-on posts without JavaScript; with JavaScript, onLinkSso is called instead. */
		ssoLinkAction?: string;
	};
</script>

<script lang="ts">
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { Spinner } from '../components/spinner/index.js';
	import SsoOutcome from './SsoOutcome.svelte';

	let {
		ssoLinkAvailable = false,
		ssoLinkBusy = false,
		ssoLinked = false,
		ssoLinkError,
		onLinkSso,
		ssoLinkAction
	}: SsoSectionProps = $props();

	function link(event: SubmitEvent) {
		if (!onLinkSso) return;
		event.preventDefault();
		if (!ssoLinkBusy) onLinkSso();
	}
</script>

{#snippet button(type: 'submit' | 'button')}
	<Button
		{type}
		variant="outline"
		class="max-w-full self-start text-center whitespace-normal"
		disabled={ssoLinkBusy}
		onclick={type === 'button' ? () => onLinkSso?.() : undefined}
	>
		{#if ssoLinkBusy}<Spinner label="Linking" />{/if}
		Link single sign-on
	</Button>
{/snippet}

{#if ssoLinkAvailable && (onLinkSso || ssoLinkAction)}
	<Card.Root class="max-w-md">
		<Card.Header>
			<Card.Title>Single sign-on</Card.Title>
			<Card.Description>
				Link this account to your single sign-on account. You will be asked to sign in there again;
				from then on your roles come from your groups there.
			</Card.Description>
		</Card.Header>
		<Card.Content class="flex flex-col gap-4">
			<SsoOutcome {ssoLinked} {ssoLinkError} />
			{#if ssoLinkAction}
				<form method="POST" action={ssoLinkAction} class="flex flex-col" onsubmit={link}>
					{@render button('submit')}
				</form>
			{:else}
				{@render button('button')}
			{/if}
		</Card.Content>
	</Card.Root>
{/if}
