<script lang="ts">
	import { page } from '$app/state';
	import { LoginScreen } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../lib/app.js';

	// LoginScreen from props, password only, outside the shell. ?app= shows another app name: the palette proof's,
	// the name its product's baselines show (testdata/reference/README.md).
	let { form } = $props();
	const shownName = $derived(page.url.searchParams.get('app') || appName);
</script>

<svelte:head><title>Sign in · {shownName}</title></svelte:head>

<LoginScreen
	appName={shownName}
	error={form?.error}
	username={form?.username}
	onSubmit={() => {}}
/>
