<script lang="ts">
	import { resolve } from '$app/paths';
	import { eagerCache } from '$lib/stores/eager-cache.js';

	export let item: any;

	// The ID stands in until the scale sets are loaded.
	$: scaleSetName = $eagerCache.scalesets?.find(set => set.id === item?.scale_set_id)?.name ?? item?.scale_set_id;
</script>

<div class="w-full min-w-0 text-sm font-medium">
{#if item?.pool_id}
	<a href={resolve(`/pools/${item.pool_id}`)} class="text-blue-600 dark:text-blue-400 hover:text-blue-500 dark:hover:text-blue-300 break-words block text-sm" title="Pool: {item.pool_id}">
		Pool: {item.pool_id}
	</a>
{:else if item?.scale_set_id}
	<a href={resolve(`/scalesets/${item.scale_set_id}`)} class="text-blue-600 dark:text-blue-400 hover:text-blue-500 dark:hover:text-blue-300 break-words block text-sm" title="Scale Set: {scaleSetName} (ID {item.scale_set_id})">
		Scale Set: {scaleSetName}
	</a>
{:else}
	<span class="text-gray-400 dark:text-gray-500 text-sm">-</span>
{/if}
</div>
