<script lang="ts">
	import * as Alert from '../components/alert/index.js';

	// How linking to single sign-on went: AccountScreen's `ssoLinked` and `ssoLinkError`.
	let { ssoLinked = false, ssoLinkError }: { ssoLinked?: boolean; ssoLinkError?: string } =
		$props();
</script>

{#if ssoLinked}
	<Alert.Root>
		<Alert.Description>Your account is linked to single sign-on.</Alert.Description>
	</Alert.Root>
{/if}
{#if ssoLinkError}
	<Alert.Root variant="destructive">
		<Alert.Description>{ssoLinkError}</Alert.Description>
	</Alert.Root>
{/if}
