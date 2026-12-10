<script lang="ts">
	import { Toaster as Sonner, type ToasterProps } from 'svelte-sonner';
	import { buttonVariants } from '../button/index.js';
	import { TOAST_MS } from './toast.js';

	// The design system's toast (COMPONENTS §8): bottom centre, 84 px up in both layouts (clear of the phone's tab
	// bar), on the inverted surface, for 6 s.
	let { ...restProps }: ToasterProps = $props();

	const OFFSET = { bottom: 84, left: 12, right: 12 };
</script>

<Sonner
	position="bottom-center"
	offset={OFFSET}
	mobileOffset={OFFSET}
	duration={TOAST_MS}
	class="toaster group"
	toastOptions={{
		unstyled: true,
		classes: {
			toast:
				'flex w-full items-center gap-3 rounded-(--radius-control) bg-foreground py-1.5 pr-1.5 pl-4 text-(length:--font-size-secondary) text-background shadow-(--shadow-menu)',
			title: 'font-medium',
			actionButton: buttonVariants({ variant: 'toast', class: 'ml-auto' }),
			cancelButton: buttonVariants({ variant: 'toast' })
		}
	}}
	{...restProps}
/>
