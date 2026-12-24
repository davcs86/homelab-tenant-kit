<script lang="ts">
	import type { Component } from 'svelte';
	import { cn } from '../../utils.js';

	// An entry's icon, or a dot where it has none, so the column of icons has no hole. The class gives the size.
	let { icon: Icon, class: className }: { icon?: Component; class: string } = $props();
</script>

{#if Icon}
	<Icon aria-hidden="true" class={cn('shrink-0', className)} />
{:else}
	<span aria-hidden="true" class={cn('grid shrink-0 place-items-center', className)}>
		<span data-nav-dot class="size-1.5 rounded-full bg-current"></span>
	</span>
{/if}
