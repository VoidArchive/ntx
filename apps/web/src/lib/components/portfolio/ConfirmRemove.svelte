<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import ActionForm from './ActionForm.svelte';

	// Remove for one stored row, behind a dialog that names it. A refusal shows in the dialog.
	let { action, id, what }: { action: string; id: bigint; what: string } = $props();
	let open = $state(false);
	let section = $state<HTMLElement | null>();

	// The row goes, and its button with it, so the focus moves to the section it was in.
	function removed() {
		section?.setAttribute('tabindex', '-1');
		section?.focus({ preventScroll: true });
	}
</script>

<button
	type="button"
	aria-label="Remove {what}"
	class="text-xs text-muted-foreground underline underline-offset-2 max-sm:py-1"
	onclick={(e) => {
		section = e.currentTarget.closest('section');
		open = true;
	}}>Remove</button
>
<Dialog.Root bind:open>
	<Dialog.Content>
		<Dialog.Header>
			<Dialog.Title>Remove {what}?</Dialog.Title>
			<Dialog.Description>You cannot undo this.</Dialog.Description>
		</Dialog.Header>
		<ActionForm {action} onSaved={removed} class="flex flex-wrap justify-end gap-2">
			<input type="hidden" name="id" value={id} />
			<Button variant="outline" onclick={() => (open = false)}>Keep it</Button>
			<Button type="submit" variant="destructive" class="text-negative-foreground">Remove</Button>
		</ActionForm>
	</Dialog.Content>
</Dialog.Root>
