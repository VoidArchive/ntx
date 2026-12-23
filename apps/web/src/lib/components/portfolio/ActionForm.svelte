<script lang="ts">
	import { tick } from 'svelte';
	import type { HTMLFormAttributes } from 'svelte/elements';
	import { enhance, type SubmitFunction } from '$app/forms';

	// A form whose refusal shows inside it, after its button, and takes the focus. The page can be
	// thousands of pixels long, so a message at the top would never be seen.
	interface Props extends HTMLFormAttributes {
		reset?: boolean; // false keeps the stored values on screen after a save
		onSaved?: (data: FormData, form: HTMLFormElement) => void;
	}
	let { children, reset = true, onSaved, ...rest }: Props = $props();

	let message = $state('');
	let refusal = $state<HTMLElement | undefined>();
	const submit: SubmitFunction = ({ formData, formElement }) => {
		message = '';
		return async ({ result, update }) => {
			if (result.type === 'failure') {
				message = String(result.data?.message ?? 'Not saved.');
				await tick();
				refusal?.focus();
				return;
			}
			await update({ reset });
			if (result.type === 'success') onSaved?.(formData, formElement);
		};
	};
</script>

<form method="POST" {...rest} use:enhance={submit}>
	{@render children?.()}
	{#if message}
		<p
			bind:this={refusal}
			tabindex="-1"
			role="alert"
			class="col-span-full basis-full text-sm whitespace-normal text-destructive"
		>
			{message}
		</p>
	{/if}
</form>
