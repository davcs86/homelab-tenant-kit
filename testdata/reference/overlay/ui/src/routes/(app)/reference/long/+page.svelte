<script lang="ts">
	import { Badge, Card, Page, PageHeader } from '@hom3lab/tenant-kit-ui';
	import { appName } from '../../../../lib/app.js';

	// A long page for the 200 % text check (DESIGN §2): cards, wrapped lines and a word with no break in it, which
	// must wrap rather than scroll the page sideways.
	const SECTIONS = [
		{
			title: 'Overview',
			body: 'Longer than a screen at every width, so it scrolls; at 200 % text it is twice as long and still never scrolls sideways.'
		},
		{
			title: 'An unbroken word',
			body: 'Averyveryverylongidentifierwithnospacesthatmustwrapinsteadofwideningthepage-0123456789abcdef'
		},
		{
			title: 'Wrapping',
			body: 'Names use overflow-wrap anywhere; containers are flex or grid with a zero minimum width.'
		},
		{ title: 'Lists', body: 'Each card holds a line of text and a list of tags.' },
		{ title: 'The end', body: 'The last card, clear of the phone’s tab bar.' }
	];
</script>

<svelte:head><title>A long page · {appName}</title></svelte:head>

<Page.Root>
	<PageHeader title="A long page" description="It scrolls, and survives 200 % text" />
	<Page.Main>
		{#each SECTIONS as section, i (section.title)}
			<Card.Root>
				<Card.Header>
					<Card.Title level={2}>{section.title}</Card.Title>
				</Card.Header>
				<Card.Content class="flex min-w-0 flex-col gap-3">
					<p class="[overflow-wrap:anywhere]">{section.body}</p>
					<ul class="flex flex-wrap gap-2" aria-label="Tags of {section.title}">
						<li><Badge variant="secondary">Part {i + 1}</Badge></li>
						<li><Badge variant="outline">Example</Badge></li>
					</ul>
				</Card.Content>
			</Card.Root>
		{/each}
	</Page.Main>
</Page.Root>
