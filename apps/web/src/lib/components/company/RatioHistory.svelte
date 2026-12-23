<script lang="ts">
	import type { Quarter } from '#lib/gen/ntx/v1/story_pb.js';

	interface Props {
		quarters: Quarter[]; // oldest first, as the story returns them
		median?: number; // the company's own three-year median PE, on the same trailing basis
		current?: number; // PE at the latest close, which moves daily while the filed figure does not
		class?: string;
	}

	let { quarters, median, current, class: className = '' }: Props = $props();

	// The last twelve quarters priced on trailing EPS (GLOSSARY: Trailing EPS); a quarter
	// without four consecutive quarters behind it, or with a trailing loss, leaves a gap.
	let rows = $derived(
		quarters
			.filter((q) => q.trailingPe !== undefined && q.trailingPe > 0)
			.map((q) => ({ period: q.period, peRatio: q.trailingPe as number }))
			.slice(-12)
	);
	// The bars can stop before the newest filing, and an old bar must not pass for today's PE.
	let endsAt = $derived(rows.at(-1)?.period);
	let upToDate = $derived(endsAt === quarters.at(-1)?.period);
	let max = $derived(Math.max(...rows.map((r) => r.peRatio), median ?? 0) * 1.15);
	const fmt = (v: number) => `${v.toLocaleString('en-NP', { maximumFractionDigits: 2 })}x`;
</script>

{#if rows.length > 0}
	<div class={className}>
		<div class="relative">
			{#if median !== undefined}
				<!-- The median as one dashed line; the bars answer the question against it. -->
				<div
					class="absolute inset-x-0 border-t border-dashed border-foreground/60"
					style="bottom: {(median / max) * 100}%"
					aria-hidden="true"
				></div>
			{/if}
			<div class="flex h-44 items-end gap-1">
				{#each rows as r, i (r.period)}
					{@const latest = upToDate && i === rows.length - 1}
					<div
						class="h-full min-w-0 flex-1 flex-col items-center justify-end {i < rows.length - 6
							? 'hidden sm:flex'
							: 'flex'}"
						title="{r.period}: PE {fmt(r.peRatio ?? 0)}"
					>
						<span
							class="relative z-1 mb-1 bg-card text-[11px] tabular-nums {latest
								? 'font-medium'
								: 'text-muted-foreground'}">{fmt(r.peRatio ?? 0)}</span
						>
						<div
							class="w-full max-w-10 rounded-t-sm {latest ? 'bg-primary' : 'bg-foreground/25'}"
							style="height: {Math.max(((r.peRatio ?? 0) / max) * 100, 1)}%"
						></div>
					</div>
				{/each}
			</div>
		</div>
		<div class="mt-1 flex gap-1">
			{#each rows as r, i (r.period)}
				<span
					class="min-w-0 flex-1 text-center text-[10px] text-muted-foreground {i < rows.length - 6
						? 'hidden sm:block'
						: 'block'}">{r.period}</span
				>
			{/each}
		</div>
		<p class="mt-3 text-xs text-muted-foreground">
			Each bar is the PE at that filing's price, on the four quarters up to it.{upToDate &&
			current !== undefined
				? ` At the latest close the PE is ${fmt(current)}.`
				: ''}
			{#if !upToDate}
				The bars end at {endsAt}. No later filing has a four-quarter PE.
				{#if current !== undefined}The check uses {fmt(current)}, the PE at the latest close.{/if}
			{/if}
			{median !== undefined ? `The dashed line is the median, ${fmt(median)}.` : ''}
		</p>
	</div>
{:else}
	<p class="text-sm text-muted-foreground {className}">
		No past filing has both a usable price and four consecutive quarters with a profit, so there is
		no PE history to show.
	</p>
{/if}
