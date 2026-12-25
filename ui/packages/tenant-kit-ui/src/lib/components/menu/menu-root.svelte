<script lang="ts">
	import { DropdownMenu as MenuPrimitive } from 'bits-ui';
	import { provideMenu, type MenuContext } from './context.js';

	let { open = $bindable(false), ...restProps }: MenuPrimitive.RootProps = $props();

	const menu = $state<MenuContext>({ trigger: null });
	provideMenu(menu);
</script>

<MenuPrimitive.Root bind:open {...restProps} />
