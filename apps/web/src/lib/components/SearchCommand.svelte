<script module lang="ts">
	export interface SearchEntry {
		symbol: string;
		name: string;
		fund?: boolean;
	}
</script>

<script lang="ts">
	import { tick } from 'svelte';
	import { goto } from '$app/navigation';
	import Search from '@lucide/svelte/icons/search';
	import X from '@lucide/svelte/icons/x';

	interface Props {
		companies?: SearchEntry[];
		variant?: 'hero' | 'compact';
		placeholder?: string;
		onSelect?: (symbol: string) => void; // instead of opening the page; then only companies are offered
		focus?: boolean; // take the cursor when the page opens
		shortcut?: boolean; // answers Ctrl+K; one search per page does
	}

	let {
		companies = [],
		variant = 'compact',
		placeholder = 'Search stocks...',
		onSelect,
		focus = false,
		shortcut = true
	}: Props = $props();

	let query = $state('');
	let isOpen = $state(false);
	let selectedIndex = $state(0);
	let inputEl = $state<HTMLInputElement | null>(null);
	const uid = $props.id();

	// The funds are a static file, not in the API's company list; fetched once the search is used.
	let funds = $state.raw<SearchEntry[]>([]);
	async function loadFunds() {
		if (onSelect || funds.length) return;
		const { default: nav } = await import('#lib/data/nav.json');
		funds = nav.map((f) => ({ symbol: f.symbol, name: f.fund_name, fund: true }));
	}
	let what = $derived(onSelect ? 'companies' : 'companies and mutual funds');

	let results = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q) return [];
		return [...companies, ...funds]
			.filter((c) => c.symbol.toLowerCase().includes(q) || c.name.toLowerCase().includes(q))
			.slice(0, 8);
	});

	function handleSelect({ symbol, fund }: SearchEntry) {
		if (onSelect) onSelect(symbol);
		else goto(fund ? `/mutual-funds/${symbol}` : `/company/${symbol}`);
		query = '';
		isOpen = false;
	}

	async function move(step: number) {
		selectedIndex = (selectedIndex + step + results.length) % results.length;
		await tick();
		document.getElementById(`${uid}-${selectedIndex}`)?.scrollIntoView({ block: 'nearest' });
	}

	function handleKeydown(e: KeyboardEvent) {
		if (!isOpen) return;
		if (e.key === 'Escape') {
			isOpen = false;
			inputEl?.blur();
			return;
		}
		if (results.length === 0) return;

		if (e.key === 'ArrowDown') {
			e.preventDefault();
			move(1);
		} else if (e.key === 'ArrowUp') {
			e.preventDefault();
			move(-1);
		} else if (e.key === 'Enter') {
			e.preventDefault();
			handleSelect(results[selectedIndex]);
		}
	}

	function handleGlobalKeydown(e: KeyboardEvent) {
		if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
			e.preventDefault();
			inputEl?.focus();
		}
	}

	function focused() {
		loadFunds();
		if (query.trim()) isOpen = true;
	}
	let showResults = $derived(isOpen && results.length > 0);
	let combobox = $derived({
		role: 'combobox' as const,
		autocomplete: 'off' as const,
		'aria-autocomplete': 'list' as const,
		'aria-expanded': showResults,
		'aria-controls': `${uid}-list`,
		'aria-activedescendant': showResults ? `${uid}-${selectedIndex}` : undefined
	});

	$effect(() => {
		if (!shortcut) return;
		window.addEventListener('keydown', handleGlobalKeydown);
		return () => window.removeEventListener('keydown', handleGlobalKeydown);
	});

	$effect(() => {
		if (query.trim()) {
			isOpen = true;
			selectedIndex = 0;
		} else {
			isOpen = false;
		}
	});
</script>

<div
	class="relative w-full"
	class:max-w-xl={variant === 'hero'}
	class:max-w-xs={variant === 'compact'}
>
	{#if variant === 'hero'}
		<!-- Hero variant: larger, centered search -->
		<div class="group relative">
			<div
				class="absolute -inset-1 rounded-2xl bg-gradient-to-r from-chart-1/20 via-positive/10 to-chart-2/20 opacity-0 blur-xl transition-opacity duration-500 group-focus-within:opacity-100"
			></div>
			<div
				class="relative flex items-center rounded-xl border border-border bg-card shadow-lg focus-within:ring-2 focus-within:ring-ring"
			>
				<Search class="ml-5 size-5 text-muted-foreground" />
				<input
					bind:this={inputEl}
					type="text"
					aria-label="Search {what} by symbol or name"
					{...combobox}
					{placeholder}
					bind:value={query}
					onkeydown={handleKeydown}
					onfocus={focused}
					onblur={() => setTimeout(() => (isOpen = false), 200)}
					class="flex-1 border-none bg-transparent px-4 py-4 text-lg placeholder:text-muted-foreground focus:ring-0 focus:outline-none"
				/>
				<kbd
					class="mr-4 hidden rounded border border-border bg-muted px-2 py-0.5 text-xs text-muted-foreground sm:inline pointer-coarse:hidden"
				>
					⌘K
				</kbd>
			</div>
		</div>
	{:else}
		<!-- Compact variant: navbar style -->
		<div
			class="relative flex items-center rounded-lg border border-border bg-background focus-within:ring-2 focus-within:ring-ring"
		>
			<Search class="ml-3 size-4 text-muted-foreground" />
			<!-- svelte-ignore a11y_autofocus -->
			<input
				bind:this={inputEl}
				autofocus={focus}
				type="text"
				aria-label="Search {what} by symbol or name"
				{...combobox}
				{placeholder}
				bind:value={query}
				onkeydown={handleKeydown}
				onfocus={focused}
				onblur={() => setTimeout(() => (isOpen = false), 200)}
				class="w-full border-none bg-transparent px-3 py-2 text-base placeholder:text-muted-foreground focus:ring-0 focus:outline-none sm:text-sm"
			/>
			{#if query}
				<button
					onclick={() => (query = '')}
					aria-label="Clear the search"
					class="mr-2 rounded p-0.5 text-muted-foreground hover:text-foreground"
				>
					<X class="size-3" />
				</button>
			{:else if shortcut}
				<kbd
					class="mr-2 hidden rounded border border-border bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground lg:inline pointer-coarse:hidden"
				>
					⌘K
				</kbd>
			{/if}
		</div>
	{/if}

	<!-- Results dropdown -->
	{#if isOpen && results.length === 0}
		<div
			role="status"
			class="absolute top-full z-50 mt-2 w-full rounded-xl border border-border bg-card px-4 py-3 text-sm text-muted-foreground shadow-2xl"
		>
			{onSelect ? 'No company matches.' : 'No company or fund matches.'}
		</div>
	{:else if isOpen}
		<div
			class="absolute top-full z-50 mt-2 w-full overflow-hidden rounded-xl border border-border bg-card shadow-2xl {variant ===
			'compact'
				? 'sm:min-w-[400px]'
				: ''}"
		>
			<div
				id="{uid}-list"
				role="listbox"
				aria-label="Matching {what}"
				class="max-h-[400px] overflow-y-auto"
			>
				{#each results as result, i (result.symbol)}
					<button
						id="{uid}-{i}"
						role="option"
						aria-selected={selectedIndex === i}
						tabindex="-1"
						onclick={() => handleSelect(result)}
						class="flex w-full items-center px-4 py-3 text-left transition-colors
							{selectedIndex === i ? 'bg-muted' : 'hover:bg-muted/50'}"
					>
						<div class="min-w-0 flex-1">
							<span class="font-serif text-lg font-medium">{result.symbol}</span>
							{#if result.fund}<span class="ml-1 text-xs text-muted-foreground">Mutual fund</span
								>{/if}
							<p class="truncate text-sm text-muted-foreground">{result.name}</p>
						</div>
					</button>
				{/each}
			</div>
			<div class="border-t border-border bg-muted/30 px-4 py-2 pointer-coarse:hidden">
				<p class="text-xs text-muted-foreground">
					<kbd class="rounded border border-border bg-background px-1">↑↓</kbd> navigate
					<kbd class="ml-2 rounded border border-border bg-background px-1">↵</kbd> select
					<kbd class="ml-2 rounded border border-border bg-background px-1">esc</kbd> close
				</p>
			</div>
		</div>
	{/if}
</div>
