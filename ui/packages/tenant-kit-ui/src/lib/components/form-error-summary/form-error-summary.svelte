<script lang="ts" module>
	/** One error; `field` is the id of the control it belongs to, if any. */
	export type FormError = { field?: string; message: string };
</script>

<script lang="ts">
	import { cn } from '../../utils.js';
	import { alertVariants } from '../alert/index.js';

	let {
		errors,
		title = 'Check the fields with a message.',
		class: className
	}: { errors: FormError[]; title?: string; class?: string } = $props();

	const uid = $props.id();
	const titleId = `${uid}-title`;
	let ref = $state<HTMLElement | null>(null);

	/** Focuses the field an error names; false when the page has no such field, or it takes no focus. */
	function focusField(id: string): boolean {
		const field = document.getElementById(id);
		field?.focus();
		return field !== null && field === document.activeElement;
	}

	// PATTERNS P1: the first refused field gets the focus; the summary only when no error names one.
	$effect(() => {
		if (errors.length === 0) return;
		if (!errors.some((error) => error.field && focusField(error.field))) ref?.focus();
	});

	// The link's own navigation would add a history entry, and Back closes the sheet a form may stand in.
	function follow(event: MouseEvent, id: string) {
		event.preventDefault();
		if (!focusField(id)) (event.currentTarget as HTMLElement).focus();
	}
</script>

{#if errors.length > 0}
	<div
		bind:this={ref}
		data-slot="form-error-summary"
		role="alert"
		tabindex="-1"
		aria-labelledby={titleId}
		class={cn(alertVariants({ variant: 'destructive' }), className)}
	>
		<h2 id={titleId} class="leading-tight font-(--control-weight)">{title}</h2>
		<ul>
			{#each errors as error, i (i)}
				{@const { field, message } = error}
				<li>
					{#if field}
						<a
							class="flex min-h-(--target-min) items-center underline underline-offset-4"
							href="#{field}"
							onclick={(event) => follow(event, field)}
						>
							{message}
						</a>
					{:else}
						<span>{message}</span>
					{/if}
				</li>
			{/each}
		</ul>
	</div>
{/if}
