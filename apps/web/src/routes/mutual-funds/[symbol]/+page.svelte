<script lang="ts">
	import { FundHeader, HoldingsTable } from '#lib/components/mutual-funds/index.js';

	let { data } = $props();

	let fund = $derived(data.fund);
</script>

<svelte:head>
	<title>{fund.symbol} - {fund.fund_name} | NTX</title>
	<meta name="description" content="{fund.fund_name} NAV and Portfolio Holdings" />
</svelte:head>

<div class="mx-auto max-w-7xl px-4 py-6">
	<FundHeader {fund} />

	<section class="mt-6 card-report">
		<HoldingsTable
			holdings={fund.holdings}
			netAssets={fund.net_assets}
			disclosure={fund.holdings_disclosure}
		/>
		<p class="mt-6 text-xs text-muted-foreground">
			{#if fund.holdings_disclosure === 'top10'}
				This fund publishes only its 10 largest holdings. The last row is the value of all its other
				shares together.
			{:else if fund.holdings_disclosure === 'none'}
				This fund does not publish which shares it holds, only their total value.
			{/if}
			Allocations are measured before the fund's liabilities are taken off, so together they can add up
			to more than its net assets.
		</p>
	</section>
</div>
