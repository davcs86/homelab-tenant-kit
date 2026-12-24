<script lang="ts">
	import { Field, FormErrorSummary, Input, type FormError } from '../../src/lib/index.js';

	let { errors, title }: { errors: FormError[]; title?: string } = $props();
	const messageOf = (id: string) => errors.find((e) => e.field === id)?.message;
</script>

<FormErrorSummary {errors} {title} />
{#each ['email', 'phone'] as id (id)}
	<Field {id} label={id} error={messageOf(id)}>
		{#snippet children(control)}
			<Input {...control} />
		{/snippet}
	</Field>
{/each}
