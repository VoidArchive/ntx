<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		summary: string; // says what is inside, "5 fiscal years"
		evidence?: boolean; // a chart or table a link to the section should open, not a note
		inline?: boolean; // from sm the content joins the grid the fold sits in
		class?: string;
		children: Snippet;
	}

	let {
		summary,
		evidence = false,
		inline = false,
		class: className = '',
		children
	}: Props = $props();
</script>

<!-- Closed on a phone; from sm the CSS shows the content whether it is open or not. -->
<details
	class="fold {inline ? 'inline-fold' : ''} {className}"
	data-evidence={evidence || undefined}
>
	<summary class="cursor-pointer py-2.5 text-sm font-medium hover:underline">{summary}</summary>
	{@render children()}
</details>

<style>
	/* A browser without ::details-content keeps the summary, so nothing is out of reach there. */
	@supports selector(::details-content) {
		@media (width >= 40rem) {
			.fold > summary {
				display: none;
			}
			.fold::details-content {
				content-visibility: visible;
			}
			.inline-fold,
			.inline-fold::details-content {
				display: contents;
			}
		}
	}
</style>
