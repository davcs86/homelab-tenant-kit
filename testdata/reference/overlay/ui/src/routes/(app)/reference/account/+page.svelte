<script lang="ts">
	import { AccountScreen, Card, DevicesSection } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../lib/app.js';

	// The kit's AccountScreen from props, so that no account changes: linked to single sign-on, with three signed-in
	// devices, last used before the capture's fixed clock (reference.ts).
	let { data } = $props();
	const devices = [
		{
			id: 'phone',
			label: 'Chrome on Android',
			current: true,
			createdAt: '2026-11-28T09:00:00Z',
			lastSeenAt: '2026-12-01T12:00:00Z'
		},
		{
			id: 'laptop',
			label: 'Firefox on Linux',
			current: false,
			createdAt: '2026-11-20T09:00:00Z',
			lastSeenAt: '2026-12-01T09:00:00Z'
		},
		{
			id: 'tablet',
			label: '',
			current: false,
			createdAt: '2026-11-29T12:00:00Z',
			lastSeenAt: '2026-11-29T12:00:00Z'
		}
	];
</script>

<svelte:head><title>Reference account · {appName}</title></svelte:head>

<AccountScreen
	user={data.user}
	passwordChange={false}
	onChangePassword={() => {}}
	ssoLinkAvailable
	ssoAccountLinked
	ssoLinkAction="/auth/link"
>
	{#snippet aside()}
		<Card.Root>
			<Card.Header><Card.Title>Signed-in devices</Card.Title></Card.Header>
			<Card.Content><DevicesSection data={{ devices }} /></Card.Content>
		</Card.Root>
	{/snippet}
</AccountScreen>
