<script lang="ts">
	import { Toaster as Sonner, type ToasterProps } from 'svelte-sonner';
	import { buttonVariants } from '../button/index.js';
	import { TOAST_MS, toastOffset } from './toast.js';

	// The design system's toast (COMPONENTS §8): bottom centre, 84 px up in both layouts (clear of the phone's tab
	// bar), on the inverted surface, for 6 s.
	let { ...restProps }: ToasterProps = $props();

	// A pressed button leaves with its toast, and the focus with it: it goes back to where it was before the toast.
	let before: EventTarget | null = null;
	const inside = (list: HTMLElement, target: EventTarget | null) =>
		target instanceof Node && list.contains(target);
</script>

<Sonner
	position="bottom-center"
	offset={toastOffset()}
	mobileOffset={toastOffset()}
	duration={TOAST_MS}
	class="toaster group"
	toastOptions={{
		unstyled: true,
		classes: {
			// An open sheet or dialog turns pointer events off on the page, but a toast's Undo must be tapped over it.
			// A toast that leaves still covers, unseen, more than it showed for 200 ms: only its buttons take a tap.
			toast:
				'pointer-events-auto data-[removed=true]:pointer-events-none data-[removed=true]:[&_:is(a,button)]:pointer-events-auto flex min-h-(--control-height) w-full flex-wrap items-center gap-x-3 rounded-(--radius-control) bg-foreground py-1.5 pr-1.5 pl-4 text-(length:--font-size-secondary) text-background shadow-(--shadow-menu)',
			// Beside a button while its longest word fits there, else over it; svelte-sonner breaks words `anywhere`.
			content: 'max-w-max min-w-0 grow basis-[min-content] wrap-break-word',
			title: 'font-medium',
			actionButton: buttonVariants({ variant: 'toast', class: 'ml-auto' }),
			cancelButton: buttonVariants({ variant: 'toast' })
		}
	}}
	onfocusin={(event) => {
		if (!inside(event.currentTarget, event.relatedTarget)) before = event.relatedTarget;
	}}
	onclick={(event) => {
		const pressed = event.target instanceof Element && event.target.closest('button');
		if (pressed && inside(event.currentTarget, document.activeElement))
			(before as HTMLElement | null)?.focus({ preventScroll: true });
	}}
	{...restProps}
/>
