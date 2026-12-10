<script lang="ts" module>
	import { tv } from 'tailwind-variants';

	// Radius by role (COMPONENTS §5): `item` for cards in dense lists, `summary` for summary and row cards, and
	// `section` (the default, v1.1's look) for form, settings and section cards.
	const cardVariants = tv({
		base: 'flex flex-col gap-3 border bg-card py-3.5 text-(length:--font-size-body) text-card-foreground',
		variants: {
			tier: {
				item: 'rounded-(--radius-card-item)',
				summary: 'rounded-(--radius-card-summary)',
				section: 'rounded-(--radius-card-section)'
			}
		},
		defaultVariants: { tier: 'section' }
	});

	export type CardTier = 'item' | 'summary' | 'section';
</script>

<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	let {
		ref = $bindable(null),
		class: className,
		tier = 'section',
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> & { tier?: CardTier } = $props();
</script>

<div
	bind:this={ref}
	data-slot="card"
	data-tier={tier}
	class={cn(cardVariants({ tier }), className)}
	{...restProps}
>
	{@render children?.()}
</div>
