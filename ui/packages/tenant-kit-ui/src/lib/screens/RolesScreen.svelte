<script lang="ts" module>
	/** Read-only: roles are defined in code. */
	export type RolesScreenProps = { roles: { name: string; permissions: string[] }[] };
</script>

<script lang="ts">
	import { Badge } from '../components/badge/index.js';
	import * as Collapsible from '../components/collapsible/index.js';
	import { EmptyState } from '../components/empty-state/index.js';
	import * as Page from '../components/page/index.js';
	import { PageHeader } from '../components/page-header/index.js';
	import * as Table from '../components/table/index.js';

	let { roles }: RolesScreenProps = $props();

	const count = (n: number) => (n === 1 ? '1 permission' : `${n} permissions`);
</script>

<Page.Root>
	<PageHeader title="Roles" />
	<Page.Main>
		{#if roles.length === 0}
			<EmptyState title="No roles are defined" />
		{:else}
			<Table.Root label="Roles">
				<Table.Caption class="sr-only">Roles and their permissions</Table.Caption>
				<Table.Header>
					<Table.Row>
						<Table.Head>Role</Table.Head>
						<Table.Head>Permissions</Table.Head>
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each roles as role (role.name)}
						<Table.Row>
							<Table.Head scope="row" class="align-top font-medium text-foreground">
								{role.name}
							</Table.Head>
							<Table.Cell>
								<!-- One collapsible per role (COMPONENTS §5), open at first so the list reads at a glance; a
							 native details element, so it folds without JavaScript. -->
								<Collapsible.Root open class="min-w-48">
									<Collapsible.Trigger>{count(role.permissions.length)}</Collapsible.Trigger>
									<Collapsible.Content>
										<ul class="flex flex-wrap gap-1">
											{#each role.permissions as permission (permission)}
												<li><Badge variant="outline">{permission}</Badge></li>
											{/each}
										</ul>
									</Collapsible.Content>
								</Collapsible.Root>
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</Page.Main>
	<Page.Aside>
		<p class="text-muted-foreground">Roles come with the app and cannot be changed here.</p>
	</Page.Aside>
</Page.Root>
