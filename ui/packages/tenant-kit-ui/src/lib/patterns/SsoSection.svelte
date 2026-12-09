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
		onLinkSso
	}: SsoSectionProps = $props();
</script>

{#if ssoLinkAvailable && onLinkSso}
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
			<Button
				variant="outline"
				class="self-start"
				disabled={ssoLinkBusy}
				onclick={() => onLinkSso()}
			>
				{#if ssoLinkBusy}<Spinner label="Linking" />{/if}
				Link single sign-on
			</Button>
		</Card.Content>
	</Card.Root>
{/if}
