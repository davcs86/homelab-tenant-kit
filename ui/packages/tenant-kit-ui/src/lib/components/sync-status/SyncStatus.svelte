<script lang="ts">
	import CheckIcon from '@lucide/svelte/icons/check';
	import CircleAlertIcon from '@lucide/svelte/icons/circle-alert';
	import ClockIcon from '@lucide/svelte/icons/clock';
	import LogInIcon from '@lucide/svelte/icons/log-in';
	import WifiOffIcon from '@lucide/svelte/icons/wifi-off';
	import type { OutboxStatus } from '../../offline/index.js';
	import { Button, buttonVariants } from '../button/index.js';

	// The outbox's state in one word and a count, with an icon: never colour alone (DESIGN §1, principle 2). Its words:
	// PATTERNS P15.
	let {
		status,
		href,
		deferSignIn,
		onopen
	}: {
		status: OutboxStatus;
		href: string;
		deferSignIn?: string;
		/** Opens the sync sheet over the page, with a sentence to say first; a plain click calls it in place of the link. */
		onopen?: (note?: string) => void;
	} = $props();

	// A thing sent in several parts is one: N is the rows of the sync sheet, where the status counts them.
	const waiting = $derived(status.waitingRows ?? status.waiting);
	const notAccepted = $derived(
		(status.stuckRows ?? status.stuck) + (status.refusedRows ?? status.refused)
	);
	const unsent = $derived(status.unsent?.count ?? 0);
	const signIn = $derived(status.state === 'sign_in');
	const word = $derived(
		signIn
			? 'Sign in to sync'
			: notAccepted > 0
				? `${notAccepted} not accepted`
				: status.state === 'offline' && waiting > 0
					? `Offline · ${waiting} waiting`
					: waiting > 0
						? `${waiting} waiting`
						: unsent > 0
							? `${unsent} not sent`
							: 'Synced'
	);
	const Icon = $derived(
		signIn
			? LogInIcon
			: notAccepted > 0
				? CircleAlertIcon
				: status.state === 'offline' && waiting > 0
					? WifiOffIcon
					: waiting > 0
						? ClockIcon
						: unsent > 0
							? CircleAlertIcon
							: CheckIcon
	);

	function open(event: MouseEvent) {
		if (!onopen || signIn || event.button !== 0) return;
		if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
		event.preventDefault();
		onopen();
	}
</script>

<!-- What is not counted yet is not "Synced". -->
{#if !status.counting || word !== 'Synced'}
	<span data-slot="sync-status" role="status" class="inline-flex min-w-0">
		{#if signIn && deferSignIn && onopen}
			<Button
				variant="outline"
				class="min-w-0 shrink wrap-anywhere whitespace-normal"
				onclick={() => onopen(deferSignIn)}
			>
				<Icon aria-hidden="true" />{word}
			</Button>
		{:else if signIn && deferSignIn}
			<span
				class="inline-flex flex-col gap-0.5 text-(length:--font-size-secondary-sm) text-foreground"
			>
				<span class="inline-flex items-center gap-2 font-(--control-weight)">
					<Icon class="size-4 shrink-0" aria-hidden="true" />{word}
				</span>
				<span class="text-muted-foreground">{deferSignIn}</span>
			</span>
		{:else}
			<!-- At 200 % text on a phone the word wraps rather than scroll the page sideways (DESIGN §2). -->
			<a
				href={signIn ? '/login' : href}
				onclick={open}
				class={buttonVariants({
					variant: word === 'Synced' ? 'ghost' : 'outline',
					class: 'min-w-0 shrink wrap-anywhere whitespace-normal'
				})}
			>
				<Icon aria-hidden="true" />{word}
			</a>
		{/if}
	</span>
{/if}
