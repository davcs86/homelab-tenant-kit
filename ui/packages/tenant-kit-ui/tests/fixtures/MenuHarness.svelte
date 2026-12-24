<script lang="ts">
	import { Menu } from '../../src/lib/index.js';

	let {
		onSelect,
		checked = $bindable(false)
	}: { onSelect: (what: string) => void; checked?: boolean } = $props();
</script>

<Menu.Root>
	<Menu.Trigger label="Actions for order 7" />
	<Menu.Content>
		<Menu.Item onSelect={() => onSelect('edit')}>Edit</Menu.Item>
		<Menu.CheckboxItem bind:checked>Only mine</Menu.CheckboxItem>
		<Menu.Separator />
		<Menu.Item destructive onSelect={() => onSelect('cancel')}>Cancel order</Menu.Item>
	</Menu.Content>
</Menu.Root>
<button type="button">After</button>
