<script lang="ts">
	import { enhance } from '$app/forms';
	import { Button, loadAgain, once } from '../../src/lib/index.js';
</script>

<!-- A button on a page that adds an entry with each press: it is busy until the page shows the entry. -->
<form method="POST" use:enhance={once(() => async () => await loadAgain())}>
	<Button type="submit">Give dose</Button>
</form>
