<script lang="ts">
	import { AccountScreen } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../lib/app.js';

	// The kit's AccountScreen from props, linked to single sign-on, so that no account changes.
	let { data } = $props();
</script>

<svelte:head><title>Reference account · {appName}</title></svelte:head>

<AccountScreen
	user={data.user}
	passwordChange={false}
	onChangePassword={() => {}}
	ssoLinkAvailable
	ssoAccountLinked
	ssoLinkAction="/auth/link"
/>
