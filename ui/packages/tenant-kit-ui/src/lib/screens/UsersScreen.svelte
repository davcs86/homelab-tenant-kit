<script lang="ts" module>
	import type { SaveFailure } from '../patterns/save-failure.js';

	export type UsersScreenProps = {
		/** `sso`: the user signs in with single sign-on, so Unlink and Change single sign-on are offered. */
		users: { id: string; username: string; roles: string[]; disabled: boolean; sso?: boolean }[];
		/** Every role a user can be given: its name, or also what it allows, in one line under the name. */
		roles: (string | { name: string; description?: string })[];
		/**
		 * Each error shows with its action: create and reset in their sheets, assign and revoke in the roles sheet. What
		 * `saveFailure` returned is shown with the step it offers.
		 */
		createError?: string;
		disableError?: string | SaveFailure;
		enableError?: string | SaveFailure;
		assignError?: string | SaveFailure;
		revokeError?: string | SaveFailure;
		resetPasswordError?: string;
		/** The last disable or role revocation was refused: no enabled user would be left to manage users. */
		lockedOut?: boolean;
		/**
		 * The user whose change disableError, enableError or lockedOut refused: it is said in that row, which opens and
		 * comes into view. Without it, it is said above the list.
		 */
		refusedId?: string;
		busy?: boolean;
		/** Set false when a create starts and true when it succeeds; true closes and clears the form. */
		created?: boolean;
		/** False when every user signs in through single sign-on: no creating, password reset or role editing. */
		localAccounts?: boolean;
		/** Said under the title when `localAccounts` is false: where people are added instead of Add user. */
		directoryNote?: string;
		/** Set false when a reset starts and true when it succeeds; true closes and clears the form. */
		passwordReset?: boolean;
		onCreate: (user: { username: string; password: string; roles: string[] }) => void;
		/**
		 * Disable and Enable. Each may return a promise of whether the change is stored: the toast then follows the answer
		 * at once, and not the changed `users`.
		 */
		onDisable: (id: string) => unknown;
		onEnable: (id: string) => unknown;
		onAssign: (grant: { id: string; role: string }) => void;
		onRevoke: (grant: { id: string; role: string }) => void;
		onResetPassword: (reset: { id: string; password: string }) => void;
		/**
		 * The Add user page: Add user becomes a link to it, which opens it in a FormSheet (`data-drawer`) and is
		 * the page itself without JavaScript. Without it, Add user opens the screen's own sheet (onCreate).
		 */
		addUserHref?: string;
		/** Each user's Reset password page, as addUserHref; without it, the screen's own sheet (onResetPassword). */
		resetPasswordHref?: (id: string) => string;
		/** Where Disable and Enable post without JavaScript (`id`); `?/disable` and `?/enable` by default. */
		formActions?: { disable?: string; enable?: string; unlink?: string };
		/** A disable or enable that went through without JavaScript: shown with Undo, as a toast is with it. */
		toggled?: { id: string; disabled: boolean };
		/**
		 * Unlinks a user's single sign-on, after its alert dialog: offered for each user with `sso` only when set.
		 * Without JavaScript Unlink posts `id` and `username` and no `confirmed` to `formActions.unlink` (`?/unlink`
		 * by default), and the app answers with `confirmUnlink`; the confirmation posts `confirmed=yes` as well.
		 */
		onUnlink?: (id: string) => void;
		/** Shown in the unlink dialog, or with confirmUnlink. */
		unlinkError?: string | SaveFailure;
		/** Set false when an unlink starts and true when it succeeds; true closes the dialog with a toast. */
		unlinked?: boolean;
		/** The user whose unlink awaits confirmation without JavaScript. */
		confirmUnlink?: { id: string; username: string };
		/** The user whose unlink went through without JavaScript: said on the page, as the toast says it. */
		unlinkedUsername?: string;
		/** What was saved on a page of its own (Add user, Reset password) without JavaScript: said on the page. */
		savedMessage?: string;
		/**
		 * Each user's Change single sign-on page, offered for each user with `sso`: a link that opens it in a FormSheet
		 * (`data-drawer`), and the page itself without JavaScript.
		 */
		relinkHref?: (id: string) => string;
	};
</script>

<script lang="ts">
	import { untrack } from 'svelte';
	import * as Alert from '../components/alert/index.js';
	import * as AlertDialog from '../components/alert-dialog/index.js';
	import { Badge } from '../components/badge/index.js';
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { Checkbox } from '../components/checkbox/index.js';
	import * as Collapsible from '../components/collapsible/index.js';
	import { EmptyState } from '../components/empty-state/index.js';
	import { Field } from '../components/field/index.js';
	import { Fieldset } from '../components/fieldset/index.js';
	import { FormActions } from '../components/form-actions/index.js';
	import { Input } from '../components/input/index.js';
	import * as Page from '../components/page/index.js';
	import { PageHeader } from '../components/page-header/index.js';
	import * as RowList from '../components/row-list/index.js';
	import RowListText from '../components/row-list/row-list-text.svelte';
	import * as Sheet from '../components/sheet/index.js';
	import { Spinner } from '../components/spinner/index.js';
	import { toast } from '../components/toaster/toast.js';
	import FailureAlert from '../patterns/FailureAlert.svelte';
	import { SENTENCES } from '../sentences.js';

	type User = UsersScreenProps['users'][number];

	let {
		users,
		roles,
		createError,
		disableError,
		enableError,
		assignError,
		revokeError,
		resetPasswordError,
		lockedOut = false,
		refusedId,
		busy = false,
		created = false,
		localAccounts = true,
		directoryNote,
		passwordReset = false,
		onCreate,
		onDisable,
		onEnable,
		onAssign,
		onRevoke,
		onResetPassword,
		addUserHref,
		resetPasswordHref,
		formActions = {},
		toggled,
		onUnlink,
		unlinkError,
		unlinked = false,
		confirmUnlink,
		unlinkedUsername,
		savedMessage,
		relinkHref
	}: UsersScreenProps = $props();

	const LOCKED_OUT =
		'That change would leave no one able to manage users. Give another user that permission first.';

	const choices = $derived(roles.map((r) => (typeof r === 'string' ? { name: r } : r)));

	let rolesForId = $state<string | null>(null);
	const rolesFor = $derived(users.find((u) => u.id === rolesForId) ?? null);

	let resetFor = $state<User | null>(null);
	let resetPassword = $state('');
	let resetRepeat = $state('');
	let resetMismatch = $state(false);

	let creating = $state(false);
	let newUsername = $state('');
	let newPassword = $state('');
	let newRepeat = $state('');
	let newRoles = $state<string[]>([]);
	let newMismatch = $state(false);

	$effect(() => {
		if (created) {
			creating = false;
			clearCreate();
		}
	});

	$effect(() => {
		if (passwordReset) resetFor = null;
	});

	// Passwords leave state whenever their sheet closes: success, Escape or the close button.
	$effect(() => {
		if (!creating) newPassword = newRepeat = '';
	});

	$effect(() => {
		if (resetFor === null) resetPassword = resetRepeat = '';
	});

	function clearCreate() {
		newUsername = '';
		newRoles = [];
		newMismatch = false;
	}

	function openCreate() {
		clearCreate();
		creating = true;
	}

	function submitCreate(event: SubmitEvent) {
		event.preventDefault();
		newMismatch = newPassword !== newRepeat;
		if (newMismatch || busy) return;
		onCreate({ username: newUsername, password: newPassword, roles: [...newRoles] });
	}

	function openReset(user: User) {
		resetMismatch = false;
		resetFor = user;
	}

	function submitReset(event: SubmitEvent) {
		event.preventDefault();
		resetMismatch = resetPassword !== resetRepeat;
		if (resetMismatch || busy || !resetFor) return;
		onResetPassword({ id: resetFor.id, password: resetPassword });
	}

	// Whether the last change was made in the Roles sheet or the unlink dialog: a lock-out is said there, and not again
	// in the row behind it.
	let fromSheet = $state(false);

	// The users prop is the only source of truth: the click is cancelled, so a box shows a role only once the app
	// confirms it, and the change is reported.
	function toggleRole(event: MouseEvent, user: User, role: string) {
		event.preventDefault();
		if (busy) return;
		fromSheet = true;
		(user.roles.includes(role) ? onRevoke : onAssign)({ id: user.id, role });
	}

	// Disable and Enable are direct (P2): no confirm; once the callback says the change is stored, or else the users
	// prop shows it, a toast says so with Undo, the opposite change. An undo's own toast offers no further Undo.
	type Change = { id: string; disabled: boolean; undo: boolean };
	let pending = $state.raw<Change | null>(null);
	let asked: Change | null = null;

	async function setDisabled(user: User, disabled: boolean, undo = false) {
		fromSheet = false;
		const change = (asked = { id: user.id, disabled, undo });
		const stored = await (disabled ? onDisable : onEnable)(user.id);
		if (stored === true) toggledToast(user, disabled, undo);
		// Only now: the list from before the change can already show what an Undo asks for.
		else if (stored !== false && asked === change) pending = change;
	}

	function toggledToast(user: User, disabled: boolean, undo: boolean) {
		if (undo) {
			toast(said(user.username, disabled));
			return;
		}
		// A leaving toast still takes a tap.
		let undone = false;
		const onClick = () => {
			if (!undone) void setDisabled(user, !disabled, true);
			undone = true;
		};
		toast(said(user.username, disabled), { action: { label: 'Undo', onClick } });
	}

	const said = (username: string, disabled: boolean) =>
		`${username} ${disabled ? 'disabled' : 'enabled'}`;

	$effect(() => {
		if (!pending) return;
		const p = pending;
		const user = users.find((u) => u.id === p.id);
		if (!user || user.disabled !== p.disabled) return;
		pending = null;
		toggledToast(user, p.disabled, p.undo);
	});

	// A refused change makes no toast.
	$effect(() => {
		if (lockedOut || disableError || enableError) asked = pending = null;
	});

	const toggledUser = $derived(toggled ? users.find((u) => u.id === toggled.id) : undefined);

	function direct(event: SubmitEvent, user: User, disabled: boolean) {
		event.preventDefault();
		if (!busy) setDisabled(user, disabled);
	}

	// Unlink cannot be undone, so it asks first: with JavaScript in an alert dialog (the consequence first); without
	// it, the post comes back as confirmUnlink and the page asks.
	let unlinking = $state<User | null>(null);
	const unlinkAction = $derived(formActions.unlink ?? '?/unlink');
	const UNLINK_CONSEQUENCE =
		'They are signed out and can no longer sign in with single sign-on. If it was their only single sign-on or directory sign-in, they also lose their roles.';
	const unlinkTitle = (username: string) => `Unlink single sign-on for ${username}?`;
	const unlinkSaid = (username: string) => `Single sign-on unlinked for ${username}`;

	function askUnlink(event: SubmitEvent, user: User) {
		event.preventDefault();
		if (!busy) unlinking = user;
	}

	function unlink(user: User) {
		if (busy) return;
		fromSheet = true;
		onUnlink?.(user.id);
	}

	// Only unlinked becoming true closes the dialog: it stays true until the next unlink starts.
	$effect(() => {
		if (!unlinked) return;
		untrack(() => {
			if (!unlinking) return;
			const username = unlinking.username;
			unlinking = null;
			toast(unlinkSaid(username));
		});
	});

	const refusals = $derived([
		disableError,
		enableError,
		lockedOut && !fromSheet && rolesFor === null && unlinking === null ? LOCKED_OUT : undefined
	]);
	const refusedRow = $derived(
		refusals.some(Boolean) ? users.find((u) => u.id === refusedId)?.id : undefined
	);
	// Which rows are open, kept over a new list. Not reactive: a row's own element is what opens and closes it.
	const opened: Record<string, boolean> = {};
	untrack(() => refusedRow && (opened[refusedRow] = true));
	let refusal = $state<HTMLElement | null>(null);

	$effect(() => {
		const row = refusal?.closest('details');
		if (!row) return;
		row.open = true;
		row.scrollIntoView({ block: 'nearest' });
	});

	const uid = $props.id();
	const confirmUnlinkTitle = `${uid}-confirm-unlink`;
</script>

{#snippet errorAlert(messages: (string | SaveFailure | undefined)[])}
	{#each messages.filter((m) => m) as message (message)}
		{#if typeof message === 'object'}
			<FailureAlert failure={message} />
		{:else}
			<Alert.Root variant="destructive">
				<Alert.Description>{message}</Alert.Description>
			</Alert.Root>
		{/if}
	{/each}
{/snippet}

{#snippet toggleForm(user: User, disabled: boolean, label: string, name: string)}
	<form
		method="POST"
		action={disabled ? (formActions.disable ?? '?/disable') : (formActions.enable ?? '?/enable')}
		class="contents"
		onsubmit={(e) => direct(e, user, disabled)}
	>
		<input type="hidden" name="id" value={user.id} />
		<Button type="submit" variant="outline" size="sm" aria-disabled={busy} aria-label={name}>
			{label}
		</Button>
	</form>
{/snippet}

{#snippet userActions(user: User)}
	{#if localAccounts}
		<Button
			variant="outline"
			size="sm"
			aria-disabled={busy}
			aria-label="Edit roles for {user.username}"
			aria-haspopup="dialog"
			onclick={() => busy || (rolesForId = user.id)}
		>
			Roles
		</Button>
		{#if resetPasswordHref}
			<Button
				variant="outline"
				size="sm"
				href={resetPasswordHref(user.id)}
				data-drawer="Reset password for {user.username}"
				disabled={busy}
				aria-label="Reset password for {user.username}"
			>
				Reset password
			</Button>
		{:else}
			<Button
				variant="outline"
				size="sm"
				aria-disabled={busy}
				aria-label="Reset password for {user.username}"
				onclick={() => busy || openReset(user)}
			>
				Reset password
			</Button>
		{/if}
	{/if}
	{#if user.sso && relinkHref}
		<Button
			variant="outline"
			size="sm"
			href={relinkHref(user.id)}
			data-drawer="Change single sign-on for {user.username}"
			disabled={busy}
			aria-label="Change single sign-on for {user.username}"
		>
			Change single sign-on
		</Button>
	{/if}
	{#if user.sso && onUnlink}
		<form method="POST" action={unlinkAction} class="contents" onsubmit={(e) => askUnlink(e, user)}>
			<input type="hidden" name="id" value={user.id} />
			<input type="hidden" name="username" value={user.username} />
			<Button
				type="submit"
				variant="outline"
				size="sm"
				aria-disabled={busy}
				aria-label="Unlink single sign-on for {user.username}"
				aria-haspopup="dialog"
			>
				Unlink single sign-on
			</Button>
		</form>
	{/if}
	<!-- One button whichever it says, so the focus stays on it. -->
	{@const label = user.disabled ? 'Enable' : 'Disable'}
	{@render toggleForm(user, !user.disabled, label, `${label} ${user.username}`)}
{/snippet}

{#snippet addUser()}
	{#if addUserHref}
		<Button href={addUserHref} data-drawer="Add user" disabled={busy}>Add user</Button>
	{:else}
		<Button aria-disabled={busy} onclick={() => busy || openCreate()}>Add user</Button>
	{/if}
{/snippet}

<Page.Root aria-busy={busy}>
	<PageHeader title="Users" description={localAccounts ? undefined : directoryNote}>
		{#snippet actions()}
			{#if busy}<Spinner label="Working" />{/if}
			{#if localAccounts && users.length > 0}{@render addUser()}{/if}
		{/snippet}
	</PageHeader>
	{#if toggled && toggledUser && toggledUser.disabled === toggled.disabled}
		<Alert.Root class="flex items-center gap-3">
			<Alert.Description class="flex-1">
				{said(toggledUser.username, toggled.disabled)}
			</Alert.Description>
			{@render toggleForm(toggledUser, !toggled.disabled, 'Undo', 'Undo')}
		</Alert.Root>
	{/if}
	{#if unlinkedUsername}
		<Alert.Root>
			<Alert.Description>{unlinkSaid(unlinkedUsername)}</Alert.Description>
		</Alert.Root>
	{/if}
	{#if savedMessage}
		<Alert.Root>
			<Alert.Description>{savedMessage}</Alert.Description>
		</Alert.Root>
	{/if}
	{#if !refusedRow}{@render errorAlert(refusals)}{/if}
	<Page.Main>
		{#if confirmUnlink}
			<Card.Root role="group" aria-labelledby={confirmUnlinkTitle}>
				<Card.Header>
					<Card.Title id={confirmUnlinkTitle}>{unlinkTitle(confirmUnlink.username)}</Card.Title>
					<Card.Description>{UNLINK_CONSEQUENCE}</Card.Description>
				</Card.Header>
				<Card.Content class="flex flex-col gap-3.5">
					{@render errorAlert([unlinkError])}
					<form method="POST" action={unlinkAction}>
						<input type="hidden" name="id" value={confirmUnlink.id} />
						<input type="hidden" name="username" value={confirmUnlink.username} />
						<input type="hidden" name="confirmed" value="yes" />
						<FormActions>
							<Button type="submit" variant="destructive">Unlink</Button>
							<Button href="?" variant="outline">Cancel</Button>
						</FormActions>
					</form>
				</Card.Content>
			</Card.Root>
		{/if}
		{#if users.length === 0}
			<EmptyState title="No users yet">
				{#if localAccounts}{@render addUser()}{/if}
			</EmptyState>
		{:else}
			<RowList.Root aria-label="Users">
				{#each users as user (user.id)}
					<li>
						<Collapsible.Root
							row
							class="scroll-mt-4 scroll-mb-24 md:scroll-mb-4"
							bind:open={() => opened[user.id] ?? false, (open) => (opened[user.id] = open)}
						>
							<Collapsible.Trigger>
								<span class="flex flex-wrap items-center gap-2">
									<RowListText title={user.username}>
										{#snippet detail()}
											<span>{user.roles.join(', ') || 'No roles'}</span>
											{#if user.sso}<span>Single sign-on</span>{/if}
										{/snippet}
									</RowListText>
									{#if user.disabled}<Badge variant="outline">Disabled</Badge>{/if}
								</span>
							</Collapsible.Trigger>
							<Collapsible.Content class="flex flex-col gap-3">
								{#if refusedRow === user.id}
									<div bind:this={refusal}>{@render errorAlert(refusals)}</div>
								{/if}
								<!-- At 200 % text a label wraps in its button. -->
								<div
									class="flex flex-wrap gap-2 [&_[data-slot=button]]:max-w-full [&_[data-slot=button]]:whitespace-normal"
								>
									{@render userActions(user)}
								</div>
							</Collapsible.Content>
						</Collapsible.Root>
					</li>
				{/each}
			</RowList.Root>
		{/if}
	</Page.Main>
</Page.Root>

<Sheet.Root bind:open={creating}>
	<Sheet.Content>
		<Sheet.Header>
			<Sheet.Title>Add user</Sheet.Title>
			<Sheet.Description class="sr-only">Fill in the form, then save.</Sheet.Description>
		</Sheet.Header>
		{@render errorAlert([createError])}
		<form class="flex flex-col gap-3.5" onsubmit={submitCreate}>
			<Field label="Username">
				{#snippet children(control)}
					<Input
						{...control}
						name="username"
						autocomplete="off"
						autocapitalize="none"
						spellcheck={false}
						required
						bind:value={newUsername}
					/>
				{/snippet}
			</Field>
			<Field label="Password">
				{#snippet children(control)}
					<Input
						{...control}
						name="password"
						type="password"
						autocomplete="new-password"
						required
						bind:value={newPassword}
					/>
				{/snippet}
			</Field>
			<Field
				label="Repeat the password"
				error={newMismatch ? SENTENCES.passwordsDiffer : undefined}
			>
				{#snippet children(control)}
					<Input
						{...control}
						name="confirm"
						type="password"
						autocomplete="new-password"
						required
						bind:value={newRepeat}
					/>
				{/snippet}
			</Field>
			<Fieldset legend="Roles">
				{#each choices as { name: role, description } (role)}
					<Checkbox
						name="roles"
						value={role}
						{description}
						checked={newRoles.includes(role)}
						onchange={(e) => {
							const on = e.currentTarget.checked;
							newRoles = on ? [...newRoles, role] : newRoles.filter((r) => r !== role);
						}}
					>
						{role}
					</Checkbox>
				{/each}
			</Fieldset>
			<Sheet.Footer>
				<Button type="submit" size="lg" aria-busy={busy} aria-disabled={busy}>Add user</Button>
				<Sheet.Close>
					{#snippet child({ props })}
						<Button variant="outline" size="lg" {...props}>Cancel</Button>
					{/snippet}
				</Sheet.Close>
			</Sheet.Footer>
		</form>
	</Sheet.Content>
</Sheet.Root>

<Sheet.Root
	open={rolesFor !== null}
	onOpenChange={(open) => {
		if (!open) rolesForId = null;
	}}
>
	{#if rolesFor}
		{@const user = rolesFor}
		<Sheet.Content>
			<Sheet.Header>
				<Sheet.Title>Roles for {user.username}</Sheet.Title>
				<Sheet.Description>Each change is saved when you make it.</Sheet.Description>
			</Sheet.Header>
			{@render errorAlert([assignError, revokeError, lockedOut ? LOCKED_OUT : undefined])}
			<fieldset class="flex flex-col">
				<legend class="sr-only">Roles</legend>
				{#each choices as { name: role, description } (role)}
					<Checkbox
						{description}
						checked={user.roles.includes(role)}
						aria-disabled={busy}
						onclick={(e) => toggleRole(e, user, role)}
					>
						{role}
					</Checkbox>
				{/each}
			</fieldset>
			<Sheet.Footer>
				<Sheet.Close>
					{#snippet child({ props })}
						<Button size="lg" {...props}>Done</Button>
					{/snippet}
				</Sheet.Close>
			</Sheet.Footer>
		</Sheet.Content>
	{/if}
</Sheet.Root>

<Sheet.Root
	open={resetFor !== null}
	onOpenChange={(open) => {
		if (!open) resetFor = null;
	}}
>
	{#if resetFor}
		<Sheet.Content>
			<Sheet.Header>
				<Sheet.Title>Reset password for {resetFor.username}</Sheet.Title>
				<Sheet.Description class="sr-only">
					Enter the new password twice, then save.
				</Sheet.Description>
			</Sheet.Header>
			{@render errorAlert([resetPasswordError])}
			<form class="flex flex-col gap-3.5" onsubmit={submitReset}>
				<Field label="New password">
					{#snippet children(control)}
						<Input
							{...control}
							name="password"
							type="password"
							autocomplete="new-password"
							required
							bind:value={resetPassword}
						/>
					{/snippet}
				</Field>
				<Field
					label="Repeat the new password"
					error={resetMismatch ? SENTENCES.passwordsDiffer : undefined}
				>
					{#snippet children(control)}
						<Input
							{...control}
							name="confirm"
							type="password"
							autocomplete="new-password"
							required
							bind:value={resetRepeat}
						/>
					{/snippet}
				</Field>
				<Sheet.Footer>
					<Button type="submit" size="lg" aria-busy={busy} aria-disabled={busy}>
						Reset password
					</Button>
					<Sheet.Close>
						{#snippet child({ props })}
							<Button variant="outline" size="lg" {...props}>Cancel</Button>
						{/snippet}
					</Sheet.Close>
				</Sheet.Footer>
			</form>
		</Sheet.Content>
	{/if}
</Sheet.Root>

<AlertDialog.Root
	open={unlinking !== null}
	onOpenChange={(open) => {
		if (!open) unlinking = null;
	}}
>
	{#if unlinking}
		{@const user = unlinking}
		<AlertDialog.Content>
			<AlertDialog.Header>
				<AlertDialog.Title>{unlinkTitle(user.username)}</AlertDialog.Title>
				<AlertDialog.Description>{UNLINK_CONSEQUENCE}</AlertDialog.Description>
			</AlertDialog.Header>
			{@render errorAlert([unlinkError, lockedOut ? LOCKED_OUT : undefined])}
			<AlertDialog.Footer>
				<Button
					variant="destructive"
					aria-busy={busy}
					aria-disabled={busy}
					onclick={() => unlink(user)}
				>
					Unlink
				</Button>
				<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			</AlertDialog.Footer>
		</AlertDialog.Content>
	{/if}
</AlertDialog.Root>
