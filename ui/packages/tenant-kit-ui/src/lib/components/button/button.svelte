<script lang="ts" module>
	import { type VariantProps, tv } from 'tailwind-variants';
	import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
	import { cn, type WithElementRef } from '../../utils.js';

	// The design system's buttons (COMPONENTS §1). v1.1's `default` (the default), `secondary`, `link` and `sm` are
	// kept and drawn within the design system: `secondary` is the outline look, `link` an inline text link, and `sm`
	// narrower at the same 48 px height. A busy button keeps its label, with `aria-busy` and `disabled`; where a second tap
	// is guarded (`once`) it is `aria-disabled`, so the focus stays on it.
	export const buttonVariants = tv({
		base: "inline-flex max-w-full shrink-0 items-center justify-center gap-2 rounded-(--radius-control) border border-transparent px-4 py-1.5 text-(length:--font-size-control) font-(--control-weight) text-center wrap-break-word select-none disabled:pointer-events-none disabled:opacity-50 aria-disabled:pointer-events-none aria-disabled:opacity-50 aria-busy:aria-disabled:pointer-events-auto [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
		variants: {
			variant: {
				default: 'bg-primary text-primary-foreground hover:bg-primary/90',
				secondary: 'border-border bg-card text-foreground hover:bg-accent',
				outline: 'border-border bg-card text-foreground hover:bg-accent',
				ghost: 'text-primary hover:underline',
				destructive: 'border-[1.5px] border-destructive bg-card text-destructive hover:bg-accent',
				link: 'text-primary-ink underline-offset-4 hover:underline',
				toast: 'px-3 text-toast-link hover:underline'
			},
			size: {
				default: 'min-h-(--control-height)',
				sm: 'min-h-(--control-height) px-3',
				lg: 'min-h-(--control-height-lg) rounded-(--radius-button-lg) px-5 text-(length:--font-size-input)',
				xl: 'min-h-(--control-height-xl) px-5',
				icon: 'size-(--control-height) px-0'
			}
		},
		// A toast's action is 44 px, inside the toast.
		compoundVariants: [{ variant: 'toast', class: 'min-h-(--target-min)' }],
		defaultVariants: { variant: 'default', size: 'default' }
	});

	export type ButtonVariant = VariantProps<typeof buttonVariants>['variant'];
	export type ButtonSize = VariantProps<typeof buttonVariants>['size'];

	export type ButtonProps = WithElementRef<HTMLButtonAttributes> &
		WithElementRef<HTMLAnchorAttributes> & {
			variant?: ButtonVariant;
			size?: ButtonSize;
		};
</script>

<script lang="ts">
	let {
		class: className,
		variant = 'default',
		size = 'default',
		ref = $bindable(null),
		href = undefined,
		type = 'button',
		disabled,
		children,
		...restProps
	}: ButtonProps = $props();
</script>

{#if href}
	<a
		bind:this={ref}
		data-slot="button"
		class={cn(buttonVariants({ variant, size }), className)}
		href={disabled ? undefined : href}
		aria-disabled={disabled}
		role={disabled ? 'link' : undefined}
		tabindex={disabled ? -1 : undefined}
		{...restProps}
	>
		{@render children?.()}
	</a>
{:else}
	<button
		bind:this={ref}
		data-slot="button"
		class={cn(buttonVariants({ variant, size }), className)}
		{type}
		{disabled}
		{...restProps}
	>
		{@render children?.()}
	</button>
{/if}
