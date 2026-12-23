<script lang="ts">
	import type { Gate } from '#lib/gen/ntx/v1/portfolio_pb.js';
	import { figure } from './gates.js';

	// The period a metric gate was read for, with its source, and the newest figure there is
	// when that period has none.
	let { gate: g }: { gate: Gate } = $props();
	const link = 'underline max-sm:inline-block max-sm:py-1';
</script>

{#if g.source}<a href={g.source} class={link} rel="noreferrer">{g.period}</a>{:else}{g.period ||
		'no period'}{/if}{#if g.sourceName}, {g.sourceName}{/if}
{#if g.lastKnown}
	<span class="block sm:max-w-56 sm:whitespace-normal"
		>latest known {figure(g.lastKnown.value, g.lastKnown.unit)},
		<a href={g.lastKnown.sourceUrl} class={link} rel="noreferrer">{g.lastKnown.period}</a>, {g
			.lastKnown.sourceName}</span
	>
{/if}
