<!--
	The v1.1 public API, as a v1.1 tenant's own pages use it: every export, prop, variant and size that kit-ui
	v1.1 had. It is compiled, never rendered: v11-api.node.test.ts runs svelte-check on it, so a v1.2 change that
	breaks a v1.1 page fails there. Add to it; never remove a line.
-->
<script lang="ts">
	import {
		AccessTokensScreen,
		AccountScreen,
		Alert,
		AppShell,
		Badge,
		Button,
		Card,
		Dialog,
		Field,
		FormErrorSummary,
		Input,
		Label,
		LoginScreen,
		PageHeader,
		RolesScreen,
		Spinner,
		Table,
		THEME_COOKIE,
		THEMES,
		Toaster,
		UsersScreen,
		badgeVariants,
		buttonVariants,
		cn,
		getTheme,
		parseTheme,
		readTheme,
		setTheme,
		themeCookie,
		toast,
		type AccessTokensScreenProps,
		type AccountScreenProps,
		type BadgeVariant,
		type ButtonProps,
		type ButtonSize,
		type ButtonVariant,
		type FieldControl,
		type FormError,
		type LoginScreenProps,
		type RolesScreenProps,
		type Theme,
		type UsersScreenProps
	} from '../../src/lib/index.js';

	const buttonVariantNames: ButtonVariant[] = [
		'default',
		'secondary',
		'outline',
		'ghost',
		'destructive',
		'link'
	];
	const buttonSizeNames: ButtonSize[] = ['default', 'sm', 'icon'];
	const badgeVariantNames: BadgeVariant[] = ['default', 'secondary', 'outline', 'destructive'];
	const alertVariantNames: Alert.AlertVariant[] = ['default', 'destructive'];
	const linkProps: ButtonProps = { href: '/docs', variant: 'link', size: 'sm' };

	const themes: readonly Theme[] = THEMES;
	const theme: Theme = parseTheme(readTheme(`${THEME_COOKIE}=dark`));
	const cookie: string = themeCookie(theme, true);
	const stored: Theme = getTheme();
	const classes: string = cn(
		buttonVariants({ variant: 'outline', size: 'icon' }),
		badgeVariants({ variant: 'secondary' }),
		Alert.alertVariants({ variant: 'destructive' })
	);
	const errors: FormError[] = [{ field: 'name', message: 'Enter a name.' }, { message: 'Failed.' }];

	let buttonRef = $state<HTMLElement | null>(null);
	let inputRef = $state<HTMLInputElement | null>(null);
	let value = $state('');
	let open = $state(false);

	const login: LoginScreenProps = {
		appName: 'Example',
		error: 'Wrong username or password.',
		busy: false,
		ssoAvailable: true,
		passwordAvailable: true,
		onSubmit: ({ username, password }) => void [username, password],
		onSso: () => {}
	};
	const account: AccountScreenProps = {
		user: { username: 'test-user', roles: ['member'] },
		error: 'Failed.',
		saved: false,
		busy: false,
		onChangePassword: ({ current, next }) => void [current, next],
		passwordChange: true,
		ssoLinkAvailable: true,
		ssoLinkBusy: false,
		ssoLinked: false,
		ssoLinkError: 'Failed.',
		onLinkSso: () => {}
	};
	const users: UsersScreenProps = {
		users: [{ id: '1', username: 'test-user', roles: ['member'], disabled: false }],
		roles: ['admin', 'member'],
		createError: 'e',
		disableError: 'e',
		enableError: 'e',
		assignError: 'e',
		revokeError: 'e',
		resetPasswordError: 'e',
		lockedOut: false,
		busy: false,
		created: false,
		localAccounts: true,
		passwordReset: false,
		onCreate: ({ username, password, roles }) => void [username, password, roles],
		onDisable: (id) => void id,
		onEnable: (id) => void id,
		onAssign: ({ id, role }) => void [id, role],
		onRevoke: ({ id, role }) => void [id, role],
		onResetPassword: ({ id, password }) => void [id, password]
	};
	const roles: RolesScreenProps = { roles: [{ name: 'admin', permissions: ['users:read'] }] };
	const tokens: AccessTokensScreenProps = {
		tokens: [{ id: '1', name: 'ci', scopes: ['read'], expiresAt: '2030-01-01T00:00:00Z' }],
		scopes: ['read'],
		created: { name: 'ci', token: 'not-a-real-token' },
		createError: 'e',
		revokeError: 'e',
		busy: false,
		revoked: false,
		onCreate: ({ name, scopes, ttl }) => void [name, scopes, ttl],
		onRevoke: (id) => void id,
		onDismissCreated: () => {}
	};

	void [themes, cookie, stored, classes, linkProps, setTheme, toast];
</script>

{#each buttonVariantNames as variant (variant)}
	{#each buttonSizeNames as size (size)}
		<Button {variant} {size} type="submit" disabled={false} onclick={() => {}}>Go</Button>
	{/each}
{/each}
<Button bind:ref={buttonRef} href="/docs" class="extra" disabled>Docs</Button>
<Button>Default</Button>

{#each badgeVariantNames as variant (variant)}
	<Badge {variant} class="extra">Badge</Badge>
{/each}
<Badge>Default</Badge>

{#each alertVariantNames as variant (variant)}
	<Alert.Root {variant} role="status" class="extra">
		<Alert.Title>Title</Alert.Title>
		<Alert.Description>Description</Alert.Description>
	</Alert.Root>
{/each}
<Alert.Root>Default</Alert.Root>

<Label for="name" class="extra">Name</Label>
<Input
	id="name"
	type="email"
	bind:ref={inputRef}
	bind:value
	aria-invalid="true"
	disabled={false}
	class="extra"
/>
<Field label="Email" hint="Hint" error="Error" id="email" class="extra">
	{#snippet children(control: FieldControl)}
		<Input {...control} />
	{/snippet}
</Field>
<FormErrorSummary {errors} title="There is a problem" class="extra" />

<Card.Root class="extra">
	<Card.Header>
		<Card.Title level={1}>One</Card.Title>
		<Card.Title level={2}>Two</Card.Title>
		<Card.Title level={3}>Three</Card.Title>
		<Card.Title>Default</Card.Title>
		<Card.Description>Description</Card.Description>
	</Card.Header>
	<Card.Content>Content</Card.Content>
	<Card.Footer>Footer</Card.Footer>
</Card.Root>

<Dialog.Root bind:open>
	<Dialog.Trigger class={buttonVariants()}>Open</Dialog.Trigger>
	<Dialog.Content closeLabel="Close" class="extra">
		<Dialog.Header>
			<Dialog.Title>Title</Dialog.Title>
			<Dialog.Description>Description</Dialog.Description>
		</Dialog.Header>
		<Dialog.Footer>
			<Dialog.Close class={buttonVariants({ variant: 'outline' })}>Cancel</Dialog.Close>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>

<Table.Root label="Fruit" class="extra">
	<Table.Caption>Fruit in stock</Table.Caption>
	<Table.Header>
		<Table.Row>
			<Table.Head>Name</Table.Head>
		</Table.Row>
	</Table.Header>
	<Table.Body>
		<Table.Row>
			<Table.Cell>Apple</Table.Cell>
		</Table.Row>
	</Table.Body>
</Table.Root>

<Spinner label="Loading" class="extra" />
<Spinner />
<Toaster position="top-center" />

<PageHeader title="Reports" description="Every report" class="extra">
	{#snippet actions()}
		<Button>New report</Button>
	{/snippet}
</PageHeader>
<PageHeader title="Plain" />

<AppShell appName="Example" homeHref="/" user={{ username: 'test-user' }} onSignOut={() => {}}>
	{#snippet nav()}
		<a href="/">Home</a>
	{/snippet}
	{#snippet actions()}
		<Button variant="ghost">Help</Button>
	{/snippet}
	<p>Page</p>
</AppShell>
<AppShell appName="Example" user={null}>
	<p>Page</p>
</AppShell>

<LoginScreen {...login} />
<AccountScreen {...account} />
<UsersScreen {...users} />
<RolesScreen {...roles} />
<AccessTokensScreen {...tokens} />
