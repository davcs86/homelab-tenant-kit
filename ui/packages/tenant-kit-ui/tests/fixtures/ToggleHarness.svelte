<script lang="ts">
	import { Toggle } from '../../src/lib/index.js';

	let pressed = $state(false);
</script>

<Toggle bind:pressed>Bold</Toggle>
<output>{pressed ? 'pressed' : 'not pressed'}</output>
