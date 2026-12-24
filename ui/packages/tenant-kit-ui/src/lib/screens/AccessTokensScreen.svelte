<script lang="ts" module>
	import type { SaveFailure } from '../patterns/save-failure.js';

	export type AccessTokensScreenProps = {
		/** `expiresAt` is an ISO 8601 timestamp. */
		tokens: { id: string; name: string; scopes: string[]; expiresAt: string }[];
		/** Every scope a token can be given. */
		scopes: string[];
		/** False when the person's roles give no access that a token could carry: no Create token, and why. */
		canCreate?: boolean;
		/** The token just created: shown while this prop holds it, never kept; a new value clears the form. */
		created?: { name: string; token: string };
		/** Shown with the new-token form. */
		createError?: string;
		/** Shown in the revoke dialog. */
		revokeError?: string | SaveFailure;
		busy?: boolean;
		/** Set false when a revoke starts and true when it succeeds; true closes the dialog with a toast. */
		revoked?: boolean;
		/** `ttl` is the lifetime in seconds. */
		onCreate: (token: { name: string; scopes: string[]; ttl: number }) => void;
		onRevoke: (id: string) => void;
		/** The user is done with the created token; the app clears `created`. */
		onDismissCreated: () => void;
		/**
		 * The Create token page: Create token becomes a link to it, which opens it in a FormSheet (`data-drawer`) and is
		 * the page itself without JavaScript. Without it, the screen shows its own new-token form (onCreate).
		 */
		newTokenHref?: string;
		/** Where the screen's own new-token form posts without JavaScript (`name`, `scopes`, `ttl`); `?/create` by default. */
		createAction?: string;
		/**
		 * Where Revoke posts without JavaScript; `?/revoke` by default. It posts `id` and `name` and no `confirmed`,
		 * and the app answers with `confirmRevoke`; the confirmation posts `confirmed=yes` as well.
		 */
		revokeAction?: string;
		/** The token whose revoke awaits confirmation without JavaScript. */
		confirmRevoke?: { id: string; name: string };
		/** The token whose revoke went through without JavaScript: said on the page, as the toast says it. */
		revokedName?: string;
	};
</script>

<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import * as Alert from '../components/alert/index.js';
	import * as AlertDialog from '../components/alert-dialog/index.js';
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { Checkbox } from '../components/checkbox/index.js';
	import { EmptyState } from '../components/empty-state/index.js';
	import { Field } from '../components/field/index.js';
	import { Fieldset } from '../components/fieldset/index.js';
	import { FormActions } from '../components/form-actions/index.js';
	import { Input } from '../components/input/index.js';
	import { NativeSelect } from '../components/native-select/index.js';
	import * as Page from '../components/page/index.js';
	import { PageHeader } from '../components/page-header/index.js';
	import * as RowList from '../components/row-list/index.js';
	import { Spinner } from '../components/spinner/index.js';
	import { toast } from '../components/toaster/toast.js';
	import { when, zoneLine } from '../dates.js';
	import { readerZone } from '../reader-zone.svelte.js';
	import FailureAlert from '../patterns/FailureAlert.svelte';

	type Token = AccessTokensScreenProps['tokens'][number];

	let {
		tokens,
		scopes,
		canCreate = true,
		created,
		createError,
		revokeError,
		busy = false,
		revoked = false,
		onCreate,
		onRevoke,
		onDismissCreated,
		newTokenHref,
		createAction = '?/create',
		revokeAction = '?/revoke',
		confirmRevoke,
		revokedName
	}: AccessTokensScreenProps = $props();

	const DAY = 24 * 60 * 60;
	const LIFETIMES = [7, 30, 90, 365].map((days) => ({
		label: `${days} days`,
		seconds: days * DAY
	}));
	const reader = readerZone();
	const zone = $derived(reader.current ?? 'UTC');

	let name = $state('');
	let chosenScopes = $state<string[]>([]);
	let ttl = $state(30 * DAY);
	let copyResult = $state('');
	let tokenInput = $state<HTMLInputElement | null>(null);
	// Copy leads until it was used, since Done closes the only view of the token. The server draws Done filled.
	let running = $state(false);
	onMount(() => (running = true));
	const copyLeads = $derived(running && !copyResult);
	let revoking = $state<Token | null>(null);

	$effect(() => {
		copyResult = '';
		if (created) {
			name = '';
			chosenScopes = [];
		}
	});

	const revokedSaid = (name: string) => `${name} revoked`;

	// Only revoked becoming true closes the dialog: it stays true until the next revoke starts.
	$effect(() => {
		if (!revoked) return;
		untrack(() => {
			if (!revoking) return;
			const { name } = revoking;
			revoking = null;
			toast(revokedSaid(name));
		});
	});

	function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy) return;
		onCreate({ name, scopes: [...chosenScopes], ttl });
	}

	async function copy(token: string) {
		try {
			await navigator.clipboard.writeText(token);
			copyResult = 'Copied';
		} catch {
			tokenInput?.focus();
			tokenInput?.select();
			copyResult = 'Could not copy. The token is selected; copy it by hand.';
		}
	}

	// With JavaScript, Revoke asks first in an alert dialog (irreversible: the consequence first); without it, the
	// post comes back as confirmRevoke and the page asks.
	function askRevoke(event: SubmitEvent, token: Token) {
		event.preventDefault();
		if (!busy) revoking = token;
	}

	function revoke() {
		if (busy || !revoking) return;
		onRevoke(revoking.id);
	}

	const CONSEQUENCE = 'Anything using this token loses access at once.';
	const uid = $props.id();
	const confirmTitle = `${uid}-confirm-revoke`;

	/** The screen's own form, for an app without a Create token page. */
	const ownForm = $derived(!newTokenHref && canCreate);
</script>

{#snippet errorAlert(message: string | SaveFailure | undefined)}
	{#if typeof message === 'object'}
		<FailureAlert failure={message} />
	{:else if message}
		<Alert.Root variant="destructive">
			<Alert.Description>{message}</Alert.Description>
		</Alert.Root>
	{/if}
{/snippet}

{#snippet createLink()}
	<Button href={newTokenHref} data-drawer="Create token" disabled={busy}>Create token</Button>
{/snippet}

<Page.Root aria-busy={busy}>
	<PageHeader title="Access tokens">
		{#snippet actions()}
			{#if busy}<Spinner label="Working" />{/if}
			{#if newTokenHref && canCreate && tokens.length > 0}{@render createLink()}{/if}
		{/snippet}
	</PageHeader>
	{#if revokedName}
		<Alert.Root>
			<Alert.Description>{revokedSaid(revokedName)}</Alert.Description>
		</Alert.Root>
	{/if}
	{#if created}
		<Alert.Root>
			<Alert.Title>Token {created.name} created</Alert.Title>
			<Alert.Description class="flex flex-col gap-3">
				<p>Copy the token now. It is not shown again.</p>
				<Field label="New token">
					{#snippet children(control)}
						<div class="flex flex-wrap gap-2">
							<Input
								{...control}
								bind:ref={tokenInput}
								class="flex-[1_1_7rem] font-mono"
								readonly
								value={created.token}
							/>
							<Button
								variant={copyLeads ? 'default' : 'outline'}
								class="max-w-full text-center whitespace-normal"
								onclick={() => copy(created.token)}
							>
								Copy the token
							</Button>
						</div>
					{/snippet}
				</Field>
				<p aria-live="polite" class="text-(length:--font-size-secondary-sm)">{copyResult}</p>
				<Button
					variant={copyLeads ? 'outline' : 'default'}
					class="self-start"
					onclick={() => onDismissCreated()}
				>
					Done
				</Button>
			</Alert.Description>
		</Alert.Root>
	{/if}
	<Page.Main>
		{#if confirmRevoke}
			<Card.Root role="group" aria-labelledby={confirmTitle}>
				<Card.Header>
					<Card.Title id={confirmTitle}>Revoke {confirmRevoke.name}?</Card.Title>
					<Card.Description>{CONSEQUENCE}</Card.Description>
				</Card.Header>
				<Card.Content class="flex flex-col gap-3.5">
					{@render errorAlert(revokeError)}
					<form method="POST" action={revokeAction}>
						<input type="hidden" name="id" value={confirmRevoke.id} />
						<input type="hidden" name="name" value={confirmRevoke.name} />
						<input type="hidden" name="confirmed" value="yes" />
						<FormActions>
							<Button type="submit" variant="destructive">Revoke</Button>
							<Button href="?" variant="outline">Cancel</Button>
						</FormActions>
					</form>
				</Card.Content>
			</Card.Root>
		{/if}
		{#if ownForm}
			<Card.Root>
				<Card.Header>
					<Card.Title>Create token</Card.Title>
				</Card.Header>
				<Card.Content class="flex flex-col gap-3.5">
					{@render errorAlert(createError)}
					<form method="POST" action={createAction} class="flex flex-col gap-3.5" onsubmit={submit}>
						<Field label="Name">
							{#snippet children(control)}
								<Input {...control} name="name" autocomplete="off" required bind:value={name} />
							{/snippet}
						</Field>
						<Fieldset legend="Scopes">
							{#each scopes as scope (scope)}
								<Checkbox
									name="scopes"
									value={scope}
									checked={chosenScopes.includes(scope)}
									onchange={(e) => {
										const on = e.currentTarget.checked;
										chosenScopes = on
											? [...chosenScopes, scope]
											: chosenScopes.filter((s) => s !== scope);
									}}
								>
									{scope}
								</Checkbox>
							{/each}
						</Fieldset>
						<Field label="Expires after">
							{#snippet children(control)}
								<NativeSelect {...control} name="ttl" bind:value={ttl}>
									{#each LIFETIMES as lifetime (lifetime.seconds)}
										<option value={lifetime.seconds}>{lifetime.label}</option>
									{/each}
								</NativeSelect>
							{/snippet}
						</Field>
						<Button
							type="submit"
							class="max-w-full self-start text-center whitespace-normal"
							aria-busy={busy}
							aria-disabled={busy}
						>
							Create token
						</Button>
					</form>
				</Card.Content>
			</Card.Root>
		{/if}
		{#if tokens.length === 0}
			{#if canCreate}
				<EmptyState
					title="No access tokens yet"
					description="A token lets a script or another app sign in as you, with only the access you choose."
				>
					{#if newTokenHref}{@render createLink()}{/if}
				</EmptyState>
			{:else}
				<EmptyState
					title="No access tokens"
					description="Your roles give no access that a token could carry. Ask an administrator for a role."
				/>
			{/if}
		{:else}
			<RowList.Root aria-label="Access tokens">
				{#each tokens as token (token.id)}
					<RowList.Row title={token.name}>
						{#snippet detail()}
							<span>{token.scopes.join(', ')}</span>
							<span>
								Expires
								<time datetime={token.expiresAt}>
									{when(token.expiresAt, Date.now(), zone)}
								</time>
							</span>
						{/snippet}
						<form
							method="POST"
							action={revokeAction}
							class="contents"
							onsubmit={(e) => askRevoke(e, token)}
						>
							<input type="hidden" name="id" value={token.id} />
							<input type="hidden" name="name" value={token.name} />
							<Button
								type="submit"
								variant="outline"
								size="sm"
								aria-disabled={busy}
								aria-label="Revoke {token.name}"
								aria-haspopup="dialog"
							>
								Revoke
							</Button>
						</form>
					</RowList.Row>
				{/each}
			</RowList.Root>
			<noscript>
				<p class="text-(length:--font-size-secondary) text-muted-foreground">
					{zoneLine(zone, reader.current)}
				</p>
			</noscript>
		{/if}
	</Page.Main>
</Page.Root>

<AlertDialog.Root
	open={revoking !== null}
	onOpenChange={(open) => {
		if (!open) revoking = null;
	}}
>
	{#if revoking}
		<AlertDialog.Content>
			<AlertDialog.Header>
				<AlertDialog.Title>Revoke {revoking.name}?</AlertDialog.Title>
				<AlertDialog.Description>{CONSEQUENCE}</AlertDialog.Description>
			</AlertDialog.Header>
			{@render errorAlert(revokeError)}
			<AlertDialog.Footer>
				<Button variant="destructive" aria-busy={busy} aria-disabled={busy} onclick={revoke}>
					Revoke
				</Button>
				<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			</AlertDialog.Footer>
		</AlertDialog.Content>
	{/if}
</AlertDialog.Root>
