<script lang="ts">
	import { toggleClass, toggleVariants } from '../../src/lib/index.js';
</script>

<!-- A GET filter's chips as links, without JavaScript (PATTERNS P4): the toggle's look on an element that is no Toggle. -->
<nav aria-label="Status">
	<a href="?status=open" class={toggleVariants({ pressed: true })} aria-current="page">Open</a>
	<a href="?status=all" class={toggleVariants()}>All</a>
	<span class={toggleClass} data-state="on">Chip</span>
</nav>
