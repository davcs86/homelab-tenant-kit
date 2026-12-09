<script lang="ts">
	import { Button, ThemeSheet } from '../../src/lib/index.js';

	let open = $state(false);
</script>

<Button onclick={() => (open = true)}>Change theme</Button>
<ThemeSheet bind:open />
