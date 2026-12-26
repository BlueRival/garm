import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/svelte';
import UpdateScaleSetModal from './UpdateScaleSetModal.svelte';
import { createMockScaleSet } from '../../test/factories.js';

vi.mock('$lib/api/client.js', () => ({
	garmApi: {
		listTemplates: vi.fn(async () => []),
		listProxies: vi.fn(async () => [])
	}
}));

vi.mock('$lib/stores/eager-cache.js', () => ({
	eagerCache: {
		subscribe: vi.fn((callback: any) => {
			callback({ repositories: [], organizations: [], enterprises: [], forgeInstances: [] });
			return () => {};
		})
	}
}));

describe('Labels of a scale set', () => {
	const submitted = vi.fn();

	beforeEach(() => {
		submitted.mockClear();
		render(UpdateScaleSetModal, {
			props: { pool: createMockScaleSet({ tags: [{ id: '1', name: 'linux' }, { id: '2', name: 'x64' }] }) },
			events: { submit: (event: CustomEvent) => submitted(event.detail) }
		} as any);
	});

	async function submit() {
		await fireEvent.click(screen.getByRole('button', { name: 'Update Scale Set' }));
		await waitFor(() => expect(submitted).toHaveBeenCalledTimes(1));
		return submitted.mock.calls[0][0];
	}

	it('sends the whole new list', async () => {
		await fireEvent.input(screen.getByPlaceholderText('Enter a tag'), { target: { value: 'gpu' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Add' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Remove tag linux' }));
		expect((await submit()).labels).toEqual(['x64', 'gpu']);
	});

	it('sends an empty list when all labels are removed', async () => {
		await fireEvent.click(screen.getByRole('button', { name: 'Remove tag linux' }));
		await fireEvent.click(screen.getByRole('button', { name: 'Remove tag x64' }));
		expect((await submit()).labels).toEqual([]);
	});

	it('sends no labels when they did not change', async () => {
		expect(await submit()).not.toHaveProperty('labels');
	});
});
