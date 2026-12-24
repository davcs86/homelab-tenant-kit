<script lang="ts" module>
	import { type VariantProps, tv } from 'tailwind-variants';

	// The design system's status (1 px border) and error (1.5 px foreground border, with a bold lead: the title). Its own
	// step stands 12 px under the text: the gap and the button's margin.
	export const alertVariants = tv({
		base: 'relative grid w-full gap-0.5 rounded-(--radius-control) bg-background px-3 py-2.5 text-(length:--font-size-secondary-sm) text-foreground has-[>svg]:grid-cols-[auto_1fr] has-[>svg]:gap-x-2 [&>svg]:size-4 [&>svg]:translate-y-0.5 [&>svg]:text-current [&:not(.flex)>[data-slot=button]]:mt-2.5',
		variants: {
			variant: {
				default: 'border border-border',
				destructive: 'border-[1.5px] border-foreground'
			}
		},
		defaultVariants: { variant: 'default' }
	});

	export type AlertVariant = VariantProps<typeof alertVariants>['variant'];
</script>

<script lang="ts">
	import type { HTMLAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	// role: "alert" interrupts (errors); "status" waits its turn (confirmations).
	let {
		ref = $bindable(null),
		class: className,
		variant = 'default',
		role = variant === 'destructive' ? 'alert' : 'status',
		children,
		...restProps
	}: WithElementRef<HTMLAttributes<HTMLDivElement>> & { variant?: AlertVariant } = $props();
</script>

<div
	bind:this={ref}
	data-slot="alert"
	{role}
	class={cn(alertVariants({ variant }), className)}
	{...restProps}
>
	{@render children?.()}
</div>
