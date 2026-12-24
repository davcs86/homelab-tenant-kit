<script lang="ts">
	import { Card, Chart, type ChartLine, type ChartPane } from '../../src/lib/index.js';

	let {
		panes,
		lines,
		source,
		format
	}: {
		panes: ChartPane[];
		lines?: ChartLine[];
		source?: string;
		format?: (value: number) => string;
	} = $props();
</script>

<Card.Root>
	<Card.Header><Card.Title>Price</Card.Title></Card.Header>
	<Card.Content>
		<Chart
			label="Price of ACME"
			summary="ACME, 40 daily bars: the last close is 139.5."
			{panes}
			{lines}
			{source}
			{format}
		/>
	</Card.Content>
</Card.Root>
