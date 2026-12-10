<script lang="ts">
	import { Button, type ButtonSize } from '../components/button/index.js';
	import { closeDrawer, isEmbed } from './drawer.js';

	// Cancel: in a FormSheet it closes the sheet (no toast); as a page it is a link back to `href`.
	let {
		href,
		size = 'lg',
		class: className = 'flex-1'
	}: { href: string; size?: ButtonSize; class?: string } = $props();

	const embed = isEmbed();
</script>

{#if embed}
	<Button type="button" variant="outline" size="lg" class="flex-1" onclick={closeDrawer}>
		Cancel
	</Button>
{:else}
	<Button {href} variant="outline" {size} class={className}>Cancel</Button>
{/if}
