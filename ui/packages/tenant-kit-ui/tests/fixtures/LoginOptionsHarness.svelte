<script lang="ts">
	import { Checkbox, LoginScreen } from '../../src/lib/index.js';

	let { onSubmit }: { onSubmit: (c: { username: string; password: string }) => void } = $props();
</script>

<LoginScreen appName="Reports" {onSubmit} ssoAvailable ssoAction="/sso/start" usernameLabel="Email">
	{#snippet options()}
		<Checkbox name="remember">Remember me</Checkbox>
	{/snippet}
	{#snippet ssoOptions()}
		<Checkbox name="keep">Keep me signed in for 14 days</Checkbox>
	{/snippet}
</LoginScreen>
