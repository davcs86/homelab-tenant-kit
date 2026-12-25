<script lang="ts">
	import {
		Card,
		Chart,
		type ChartLine,
		type ChartMarker,
		type ChartPane
	} from '../../src/lib/index.js';

	let {
		panes,
		lines,
		markers,
		source,
		format,
		zone
	}: {
		panes: ChartPane[];
		lines?: ChartLine[];
		markers?: ChartMarker[];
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
			{markers}
			{source}
			{format}
			{zone}
		/>
	</Card.Content>
</Card.Root>
