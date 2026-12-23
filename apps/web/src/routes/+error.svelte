<script lang="ts">
	import { page } from '$app/state';
	import SearchCommand from '#lib/components/SearchCommand.svelte';

	let missing = $derived(page.status === 404);
	// "Not Found" and "Internal Error" are SvelteKit's own words and say nothing more.
	let detail = $derived(
		['Not Found', 'Internal Error'].includes(page.error?.message ?? '') ? '' : page.error?.message
	);
	let title = $derived(missing ? 'Page not found' : 'This page did not load');
</script>

<svelte:head>
	<title>{title} · NTX</title>
</svelte:head>

<div class="mx-auto max-w-7xl px-4 py-6">
	<section class="card-report">
		<h1 class="font-serif text-3xl font-medium tracking-tight">{title}</h1>
		<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">
			{#if missing}
				There is nothing at this address. Search for a company or a fund, or go back to the home
				page.
			{:else}
				Something went wrong on our side. Try again in a few minutes.
			{/if}
		</p>
		{#if detail}<p class="mt-2 text-sm text-muted-foreground">{detail}</p>{/if}
		<div class="mt-6 flex flex-wrap items-center gap-4">
			<SearchCommand
				companies={page.data.search ?? []}
				placeholder="Symbol or name"
				shortcut={false}
			/>
			<a href="/" class="py-1 text-sm underline underline-offset-2">Home</a>
		</div>
		<p class="mt-6 text-xs text-muted-foreground">Error {page.status}</p>
	</section>
</div>
