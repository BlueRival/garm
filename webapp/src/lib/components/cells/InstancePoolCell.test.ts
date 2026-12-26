import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import { writable } from 'svelte/store';
import InstancePoolCell from './InstancePoolCell.svelte';

const cache = vi.hoisted(() => ({ store: null as any }));

vi.mock('$lib/stores/eager-cache.js', () => ({
	eagerCache: { subscribe: (fn: (state: any) => void) => cache.store.subscribe(fn) }
}));

describe('InstancePoolCell', () => {
	it('shows the name of the scale set once it is known', async () => {
		cache.store = writable({ scalesets: [] });
		render(InstancePoolCell, { item: { scale_set_id: 13 } });
		const link = screen.getByRole('link');
		expect(link).toHaveTextContent('Scale Set: 13');

		cache.store.set({ scalesets: [{ id: 12, name: 'other' }, { id: 13, name: 'linux-small' }] });
		await tick();
		expect(link).toHaveTextContent('Scale Set: linux-small');
		expect(link).toHaveAttribute('href', '/scalesets/13');
		// In a narrow column the name goes on in the next line.
		expect(link).toHaveClass('break-words');
		expect(link).not.toHaveClass('truncate');
	});

	it('shows the pool of a pool runner', () => {
		cache.store = writable({});
		render(InstancePoolCell, { item: { pool_id: 'pool-1' } });
		expect(screen.getByRole('link')).toHaveTextContent('Pool: pool-1');
	});
});
