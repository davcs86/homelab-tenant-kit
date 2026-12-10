<script lang="ts">
	import { LoginScreen } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../lib/app.js';

	// LoginScreen from props, password only, outside the shell.
	let { form } = $props();
</script>

<svelte:head><title>Sign in · {appName}</title></svelte:head>

<LoginScreen {appName} error={form?.error} username={form?.username} onSubmit={() => {}} />
