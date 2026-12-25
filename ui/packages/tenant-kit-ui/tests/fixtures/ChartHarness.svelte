<script lang="ts">
	import { Card, Chart, type ChartLine, type ChartPane } from '../../src/lib/index.js';

	let {
		panes,
		lines,
		source,
		format,
		zone
	}: {
		panes: ChartPane[];
		lines?: ChartLine[];
		source?: string;
		format?: (value: number) => string;
		zone?: string;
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
			{zone}
		/>
	</Card.Content>
</Card.Root>
