<script lang="ts">
	import { UndoAlert } from '../../src/lib/index.js';

	let { data = { id: 'i-7' } }: { data?: Record<string, string | string[]> } = $props();
</script>

<UndoAlert message="Item added." action="?/undo" {data} />
