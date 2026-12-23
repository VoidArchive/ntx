<script lang="ts">
	import ActionForm from './ActionForm.svelte';
	import { GateDirection, GateKind, type Gate } from '#lib/gen/ntx/v1/portfolio_pb.js';
	import { byVerdict, directions, figure, isEvent, metrics, verdictOf } from './gates.js';

	// One holding's gates with their verdicts, a remove per row and the entry form.
	let { symbol, gates }: { symbol: string; gates: Gate[] } = $props();

	const field = 'h-8 rounded-md border border-input bg-background px-2 text-base sm:text-sm';
	const button = 'h-8 rounded-md border border-input bg-background px-3 text-sm hover:bg-accent';
	const today = new Date().toISOString().slice(0, 10);

	let kind = $state(GateKind.METRIC);
	let sorted = $derived([...gates].sort(byVerdict));
</script>

<h3 class="text-xs text-muted-foreground">Gates</h3>
<!-- On a phone a row reads verdict, value, period, then the gate; an event gate has only its words. -->
<table class="mt-1 w-full text-sm tabular-nums max-sm:block sm:[&_td+td]:pl-3">
	<tbody class="max-sm:block">
		{#each sorted as g (g.id)}
			<tr
				class="border-b border-border/50 max-sm:flex max-sm:flex-wrap max-sm:items-baseline max-sm:gap-x-3"
			>
				<td
					class="py-1 {isEvent(g)
						? 'max-sm:min-w-0 max-sm:flex-1'
						: 'max-sm:order-1 max-sm:basis-full max-sm:pt-0'}"
				>
					{g.label}
					{#if isEvent(g)}
						<span class="text-xs text-muted-foreground">· checked {g.checkedOn || 'never'}</span>
					{/if}
				</td>
				<td class="py-1 text-right max-sm:empty:hidden">
					{#if !isEvent(g)}
						{figure(g.value, g.unit)}{#if g.prior !== undefined}
							<span class="text-xs text-muted-foreground"> vs {figure(g.prior, g.unit)}</span>{/if}
					{/if}
				</td>
				<td class="py-1 text-xs text-muted-foreground max-sm:empty:hidden">
					{#if !isEvent(g)}
						{#if g.source}<a
								href={g.source}
								class="underline max-sm:inline-block max-sm:py-1"
								rel="noreferrer">{g.period}</a
							>{:else}{g.period || 'no period'}{/if}
					{/if}
				</td>
				<td class="py-1 font-medium max-sm:-order-1 max-sm:empty:hidden">{verdictOf(g)}</td>
				<td class="py-1 text-right whitespace-nowrap max-sm:ml-auto">
					{#if isEvent(g)}
						<!-- Ticking keeps the words and stamps today (spec: "ticked at each review"). -->
						<ActionForm action="?/gate" class="inline">
							<input type="hidden" name="id" value={g.id} />
							<input type="hidden" name="symbol" value={symbol} />
							<input type="hidden" name="kind" value={GateKind.EVENT} />
							<input type="hidden" name="text" value={g.text} />
							<input type="hidden" name="checked_on" value={today} />
							<button
								type="submit"
								class="mr-2 text-xs text-muted-foreground underline underline-offset-2 max-sm:py-1"
								>Tick today</button
							>
						</ActionForm>
					{/if}
					<ActionForm action="?/deleteGate" class="inline">
						<input type="hidden" name="id" value={g.id} />
						<button
							type="submit"
							class="text-xs text-muted-foreground underline underline-offset-2 max-sm:py-1"
							>Remove</button
						>
					</ActionForm>
				</td>
			</tr>
		{:else}
			<tr><td class="py-1 text-muted-foreground">No gates written.</td></tr>
		{/each}
	</tbody>
</table>
<ActionForm action="?/gate" class="mt-3 flex flex-wrap items-center gap-2 text-sm">
	<input type="hidden" name="symbol" value={symbol} />
	<select name="kind" bind:value={kind} class={field} aria-label="Gate kind">
		<option value={GateKind.METRIC}>Metric</option>
		<option value={GateKind.EVENT}>Event</option>
	</select>
	{#if kind === GateKind.METRIC}
		<span>Warn me when</span>
		<select name="metric" class={field} aria-label="Metric">
			{#each metrics as m (m.value)}<option value={m.value}>{m.label}</option>{/each}
		</select>
		<select name="direction" class={field} aria-label="Direction">
			{#each directions as d (d.value)}<option
					value={d.value}
					selected={d.value === GateDirection.BELOW}>{d.label}</option
				>{/each}
		</select>
		<input
			type="number"
			name="threshold"
			step="any"
			aria-label="Threshold"
			placeholder="number"
			class="{field} w-28"
		/>
		<span>for</span>
		<input
			type="number"
			name="periods"
			min="1"
			step="1"
			defaultValue="1"
			aria-label="Periods in a row"
			class="{field} w-16"
		/>
		<span>periods in a row</span>
	{:else}
		<input
			type="text"
			name="text"
			required
			aria-label="Event"
			placeholder="what would break the thesis"
			class="{field} min-w-64 flex-1"
		/>
		<input
			type="date"
			name="checked_on"
			defaultValue={today}
			class={field}
			aria-label="Checked on"
		/>
	{/if}
	<button type="submit" class={button}>Write</button>
</ActionForm>
