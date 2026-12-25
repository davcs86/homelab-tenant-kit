<script lang="ts" module>
	/** Read-only: roles are defined in code. */
	export type RolesScreenProps = {
		/** `description`: what the role allows, in one line, under its name; nothing is shown without it. */
		roles: { name: string; permissions: string[]; description?: string }[];
	};
</script>

<script lang="ts">
	import { Badge } from '../components/badge/index.js';
	import * as Collapsible from '../components/collapsible/index.js';
	import { EmptyState } from '../components/empty-state/index.js';
	import * as Page from '../components/page/index.js';
	import { PageHeader } from '../components/page-header/index.js';
	import * as RowList from '../components/row-list/index.js';
	import RowListText from '../components/row-list/row-list-text.svelte';

	let { roles }: RolesScreenProps = $props();

	const count = (n: number) => (n === 1 ? '1 permission' : `${n} permissions`);
</script>

<Page.Root>
	<PageHeader title="Roles" />
	<Page.Main>
		{#if roles.length === 0}
			<EmptyState title="No roles are defined" />
		{:else}
			<RowList.Root aria-label="Roles">
				{#each roles as role (role.name)}
					<li>
						<!-- Open at first, so the list reads at a glance. -->
						<Collapsible.Root row open>
							<Collapsible.Trigger>
								<RowListText title={role.name}>
									{#snippet detail()}
										{#if role.description}<span class="basis-full">{role.description}</span>{/if}
										<span>{count(role.permissions.length)}</span>
									{/snippet}
								</RowListText>
							</Collapsible.Trigger>
							<Collapsible.Content>
								<ul class="flex flex-wrap gap-1">
									{#each role.permissions as permission (permission)}
										<li>
											<Badge
												variant="outline"
												class="h-auto min-h-6 max-w-full py-px wrap-anywhere whitespace-normal"
											>
												{permission}
											</Badge>
										</li>
									{/each}
								</ul>
							</Collapsible.Content>
						</Collapsible.Root>
					</li>
				{/each}
			</RowList.Root>
		{/if}
	</Page.Main>
	<Page.Aside>
		<p class="text-muted-foreground">Roles come with the app and cannot be changed here.</p>
	</Page.Aside>
</Page.Root>
