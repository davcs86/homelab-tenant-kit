<script lang="ts">
	import { Toaster } from '../../src/lib/index.js';
	import NewUserPage from './routes/(app)/users/new/+page.svelte';
</script>

<!-- The form page on its own, as without a sheet. -->
<NewUserPage data={{ team: 'Ops' }} />
<Toaster />
