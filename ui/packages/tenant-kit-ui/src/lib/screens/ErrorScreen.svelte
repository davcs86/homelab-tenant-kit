<script lang="ts" module>
	export type ErrorScreenProps = {
		appName: string;
		/** The page's status and message (page.status, page.error.message), which DESIGN §8.3 puts into words. */
		status: number;
		message?: string;
		/** Loads the page's data again. Without it, and without JavaScript, Try again opens the address again. */
		onRetry?: () => void | Promise<void>;
		/** The screens that work with no connection, listed when there is none. */
		entries?: { href: string; label: string }[];
	};
</script>

<script lang="ts">
	import { page } from '$app/state';
	import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
	import { Button } from '../components/button/index.js';
	import * as Card from '../components/card/index.js';
	import { SENTENCES } from '../sentences.js';

	// The page of a failed request (DESIGN §3.4, §8.3): the standalone card of Sign in, outside the shell.
	let { appName, status, message, onRetry, entries = [] }: ErrorScreenProps = $props();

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

	const missing = $derived(!offline && (status === 404 || status === 403));
	const words = $derived.by(() => {
		if (offline) return { title: 'No connection', text: "Try again when you're back online." };
		if (missing)
			return {
				title: 'Page not found',
				text: 'It may have moved, or you may not have access to it.'
			};
		if (status === 503 || status === 504)
			return {
				title: "Can't reach the server",
				text: 'Try again in a moment.'
			};
		return {
			title: 'Something went wrong',
			text: message && !UNWORDED.test(message) ? message : SENTENCES.serverError
		};
	});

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
			{#if offline && entries.length > 0}
				<nav aria-label="Available offline">
					<ul>
						{#each entries as entry (entry.href)}
							<li>
								<a
									href={entry.href}
									class="flex min-h-(--control-height) items-center justify-between gap-2 font-semibold"
								>
									{entry.label}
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
				<Button
					href={page.url.pathname + page.url.search}
					size="xl"
					class="w-full"
					data-sveltekit-reload
					onclick={retry}
				>
					Try again
				</Button>
			{/if}
		</Card.Content>
	</Card.Root>
</main>
