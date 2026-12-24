<script lang="ts">
	import type { Company } from '#lib/gen/ntx/v1/common_pb.js';
	import type { GetCompanyStoryResponse } from '#lib/gen/ntx/v1/story_pb.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import Sparkles from '@lucide/svelte/icons/sparkles';
	import Copy from '@lucide/svelte/icons/copy';
	import Check from '@lucide/svelte/icons/check';
	import { researchPrompt } from '#lib/research-prompt.js';

	interface Props {
		company: Company;
		story?: GetCompanyStoryResponse;
	}

	let { company, story }: Props = $props();

	let dialogOpen = $state(false);
	let copied = $state(false);

	let prompt = $derived(researchPrompt(company, story));

	async function copyPrompt() {
		if (!prompt) return;
		await navigator.clipboard.writeText(prompt);
		copied = true;
		setTimeout(() => (copied = false), 2000);
	}
</script>

<Button variant="outline" size="sm" onclick={() => (dialogOpen = true)}>
	<Sparkles class="size-4" />
	AI Research
</Button>

<Dialog.Root bind:open={dialogOpen}>
	<Dialog.Content class="max-w-2xl">
		<Dialog.Header>
			<Dialog.Title class="flex items-center gap-2">
				<Sparkles class="size-5" />
				AI Research Prompt
			</Dialog.Title>
			<Dialog.Description>
				Paste this prompt into an AI assistant such as ChatGPT or Claude to explain the results and
				check the figures against the filings.
			</Dialog.Description>
		</Dialog.Header>
		<div class="flex min-w-0 flex-col gap-2">
			<Button variant="secondary" size="sm" class="self-end" onclick={copyPrompt}>
				{#if copied}
					<Check class="size-4" />
					Copied
				{:else}
					<Copy class="size-4" />
					Copy
				{/if}
			</Button>
			<pre
				class="max-h-[400px] overflow-auto rounded-lg bg-muted p-4 text-sm whitespace-pre-wrap">{prompt}</pre>
		</div>
		<Dialog.Footer>
			<Button variant="outline" onclick={() => (dialogOpen = false)}>Close</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
