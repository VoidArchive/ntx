<script lang="ts">
	let { text }: { text: string } = $props();
</script>

<!-- A table cell's figure; words in its place ("not recorded") are small and may take two lines, so a
     gap never widens the table. -->
{#if /\d/.test(text)}{text}{:else}<span
		class="inline-block text-[11px] leading-3 whitespace-normal text-muted-foreground">{text}</span
	>{/if}
