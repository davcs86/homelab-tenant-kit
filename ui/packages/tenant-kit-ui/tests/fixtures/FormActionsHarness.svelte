<script lang="ts">
	import { Button, FormActions } from '../../src/lib/index.js';

	let { submit = 'Save' }: { submit?: string } = $props();
</script>

<FormActions>
	<Button type="submit" size="lg">{submit}</Button>
	<!-- A link, as FormCancel is on a page. -->
	<Button href="/users" variant="outline" size="lg" class="flex-1">Cancel</Button>
</FormActions>
