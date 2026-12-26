import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/svelte';
import { tick } from 'svelte';
import Navigation from './Navigation.svelte';

type Navigated = (navigation: { to: { url: URL } | null }) => void;
const navigation = vi.hoisted(() => ({ callback: null as unknown }));

vi.mock('$app/navigation', () => ({
	afterNavigate: (callback: Navigated) => {
		navigation.callback = callback;
	},
	goto: vi.fn()
}));

vi.mock('$lib/stores/websocket.js', () => ({
	websocketStore: { subscribe: (fn: (state: object) => void) => { fn({ connected: true }); return () => {}; } }
}));

vi.mock('$lib/stores/eager-cache.js', () => ({
	eagerCache: { subscribe: (fn: (state: object) => void) => { fn({}); return () => {}; } }
}));

function highlighted(): string[] {
	return screen.getAllByRole('link')
		.filter(link => link.classList.contains('bg-gray-100'))
		.map(link => link.getAttribute('href') ?? '');
}

async function open(path: string) {
	(navigation.callback as Navigated)({ to: { url: new URL(path, 'http://localhost') } });
	await tick();
}

describe('Navigation', () => {
	beforeEach(() => {
		window.matchMedia = vi.fn().mockReturnValue({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() });
	});

	it('highlights the page that is open after each navigation', async () => {
		render(Navigation);
		for (const path of ['/logs', '/scalesets', '/instances']) {
			await open(path);
			const links = highlighted();
			expect(links.length).toBeGreaterThan(0);
			expect(new Set(links)).toEqual(new Set([path]));
		}
	});

	it('highlights the menu entry of a page below it', async () => {
		render(Navigation);
		for (const [path, entry] of [['/scalesets/45', '/scalesets'], ['/instances/gh-1', '/instances'], ['/', '/']]) {
			await open(path);
			expect(new Set(highlighted())).toEqual(new Set([entry]));
		}
	});
});
