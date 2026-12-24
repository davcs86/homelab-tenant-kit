<script lang="ts" module>
	import type { NavEntry } from '../components/app-shell/index.js';

	export type ErrorScreenProps = {
		appName: string;
		/** The page's status and message (page.status, page.error.message), which DESIGN §8.3 puts into words. */
		status?: number;
		message?: string;
		/** Words in place of those for a status, and of Try again: the offline pages of the kit (DESIGN §8.7). */
		notice?: { title: string; text: string; action?: string };
		/** Loads the page's data again. Without it, and without JavaScript, Try again opens the address again. */
		onRetry?: () => void | Promise<void>;
		/** The screens that work with no connection, listed when there is none, or with a notice. */
		entries?: Pick<NavEntry, 'href' | 'label' | 'icon'>[];
	};
</script>

<script lang="ts">
	import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
	import NavMark from '../components/app-shell/NavMark.svelte';
	import { Button, buttonVariants } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { SENTENCES } from '../sentences.js';

	// The page of a failed request (DESIGN §3.4, §8.3): the standalone card of Sign in, outside the shell.
	let { appName, status, message, notice, onRetry, entries = [] }: ErrorScreenProps = $props();

	// SvelteKit's words for what fails or is refused before the app words it, and for an error() without a message.
	const UNWORDED =
		/^(Internal Error|Bad Request|Malformed URI|Method Not Allowed|Payload Too Large|Unsupported Media Type|Error: \d{3})$/;

	// Looked at when the error comes and after each retry, not when the connection changes: the words then stay those
	// of what failed.
	let offline = $state(false);
	const look = () => (offline = !navigator.onLine);
	$effect(() => {
		void [status, message];
		look();
	});

	const missing = $derived(!notice && !offline && (status === 404 || status === 403));
	const words = $derived.by((): { title: string; text: string } => {
		if (notice) return notice;
		if (offline) return { title: 'No connection', text: 'Try again when you’re back online.' };
		if (missing)
			return {
				title: 'Page not found',
				text: 'It may have moved, or you may not have access to it.'
			};
		if (status === 503 || status === 504)
			return {
				title: 'Can’t reach the server',
				text: 'Try again in a moment.'
			};
		return {
			title: 'Something went wrong',
			text: message && !UNWORDED.test(message) ? message : SENTENCES.serverError
		};
	});

	// The address of the document itself: the worker answers any address with the offline page.
	const HERE = '';

	async function retry(event: MouseEvent) {
		if (!onRetry) return;
		event.preventDefault();
		await onRetry();
		look();
	}
</script>

<svelte:head><title>{words.title} · {appName}</title></svelte:head>

<main class="flex min-h-dvh items-center justify-center bg-background px-5 py-6 text-foreground">
	<Card.Root class="w-full max-w-100">
		<Card.Header>
			<Card.Title level={1}>{words.title}</Card.Title>
			<Card.Description>{words.text}</Card.Description>
		</Card.Header>
		<Card.Content class="flex flex-col gap-3.5">
			{#if (offline || notice) && entries.length > 0}
				<nav aria-label="Available offline">
					<ul>
						{#each entries as entry (entry.href)}
							<li>
								<a
									href={entry.href}
									class="flex min-h-(--control-height) items-center gap-2 font-semibold"
								>
									<NavMark icon={entry.icon} class="size-5" />
									<span class="min-w-0 flex-1 wrap-anywhere">{entry.label}</span>
									<ChevronRightIcon
										aria-hidden="true"
										class="size-4 shrink-0 text-muted-foreground"
									/>
								</a>
							</li>
						{/each}
					</ul>
				</nav>
			{/if}
			{#if missing}
				<Button href="/" size="xl" class="w-full">Go to the home page</Button>
			{:else}
				<a
					href={HERE}
					class={buttonVariants({ size: 'xl', class: 'w-full' })}
					data-sveltekit-reload
					onclick={retry}
				>
					{notice?.action ?? 'Try again'}
				</a>
			{/if}
		</Card.Content>
	</Card.Root>
</main>
