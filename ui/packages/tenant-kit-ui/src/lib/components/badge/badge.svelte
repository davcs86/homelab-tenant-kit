<script lang="ts" module>
	import { type VariantProps, tv } from 'tailwind-variants';

	// The design system's badge (COMPONENTS §6): the state is in its words, and v1.1's variants all draw it. A class
	// of the app's that sets --badge-tone to a token gives its text and border that colour (v1.8).
	export const badgeVariants = tv({
		base: 'inline-flex h-6 w-fit shrink-0 items-center gap-1 rounded-(--radius-pill) border border-(--badge-tone,var(--border)) bg-card px-2 text-(length:--font-size-meta-sm) font-(--control-weight) whitespace-nowrap text-(--badge-tone,var(--muted-foreground)) [&>svg]:size-3 [&>svg]:shrink-0',
		variants: {
			variant: { default: '', secondary: '', outline: '', destructive: '' }
		},
		defaultVariants: { variant: 'default' }
	});

	export type BadgeVariant = VariantProps<typeof badgeVariants>['variant'];
</script>

<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	let {
		ref = $bindable(null),
		class: className,
		variant = 'default',
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLSpanElement>> & { variant?: BadgeVariant } = $props();
</script>

<span
	bind:this={ref}
	data-slot="badge"
	class={cn(badgeVariants({ variant }), className)}
	{...restProps}
>
	{@render children?.()}
</span>
