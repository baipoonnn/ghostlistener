<script lang="ts">
	import ListPlusIcon from '@lucide/svelte/icons/list-plus';
	import CheckIcon from '@lucide/svelte/icons/check';
	import XIcon from '@lucide/svelte/icons/x';

	let { queued, class: size = 'size-5' }: { queued: boolean; class?: string } = $props();
</script>

<!-- Goes inside a button with the group/queue class. Once queued, the filled
     check turns into a cross on hover or focus, because a click takes it out. -->
{#if queued}
	<span
		class="grid {size} place-items-center rounded-full bg-primary text-primary-foreground group-hover/queue:hidden group-focus-visible/queue:hidden"
	>
		<CheckIcon class="size-[70%]" strokeWidth={3} />
	</span>
	<XIcon class="hidden {size} group-hover/queue:block group-focus-visible/queue:block" />
{:else}
	<ListPlusIcon class={size} />
{/if}
