<script lang="ts">
	import { Collapsible, RowList } from '../../src/lib/index.js';
</script>

<div class="flex flex-col gap-3 px-4">
	<div data-testid="short">
		<Collapsible.Root><Collapsible.Trigger>Chart data</Collapsible.Trigger></Collapsible.Root>
	</div>
	<div data-testid="sentence">
		<Collapsible.Root>
			<Collapsible.Trigger>Send the summary automatically</Collapsible.Trigger>
		</Collapsible.Root>
	</div>
	<div data-testid="too long">
		<Collapsible.Root>
			<Collapsible.Trigger>Benachrichtigungseinstellungen</Collapsible.Trigger>
		</Collapsible.Root>
	</div>
	<RowList.Root aria-label="Roles">
		<li data-testid="row">
			<Collapsible.Root row>
				<Collapsible.Trigger>
					<span class="block">admin</span><span class="block">12 permissions</span>
				</Collapsible.Trigger>
			</Collapsible.Root>
		</li>
	</RowList.Root>
</div>
