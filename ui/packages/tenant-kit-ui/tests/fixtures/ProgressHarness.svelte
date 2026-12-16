<script lang="ts">
	import { Progress } from '../../src/lib/index.js';
</script>

<Progress value={30} aria-label="Upload" />
<Progress value={null} aria-label="Waiting" />
<Progress value={60} aria-label="Goal" class="progress-goal" />
<div data-testid="swatch-primary" class="h-2 w-8 bg-primary"></div>
<div data-testid="swatch-destructive" class="h-2 w-8 bg-destructive"></div>

<style>
	/* A tenant's own colour for one bar: a token, set as --progress-indicator in a class of its own. */
	:global(.progress-goal) {
		--progress-indicator: var(--destructive);
	}
</style>
