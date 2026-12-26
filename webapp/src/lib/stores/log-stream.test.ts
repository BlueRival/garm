import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { get } from 'svelte/store';

class RefusedWebSocket {
	static CONNECTING = 0;
	static OPEN = 1;
	static opened = 0;
	readyState = RefusedWebSocket.CONNECTING;
	onclose: ((event: { code: number; reason: string }) => void) | null = null;

	constructor() {
		RefusedWebSocket.opened++;
		setTimeout(() => {
			this.readyState = 3;
			this.onclose?.({ code: 1006, reason: '' });
		}, 0);
	}

	close() {}
}

function serverAnswers(status: number, body: string) {
	vi.stubGlobal('fetch', vi.fn(async () => new Response(body, { status })));
}

describe('log stream that the server refuses', () => {
	beforeEach(() => {
		vi.resetModules();
		vi.useFakeTimers();
		RefusedWebSocket.opened = 0;
		vi.stubGlobal('WebSocket', RefusedWebSocket);
	});

	afterEach(() => {
		vi.useRealTimers();
		vi.unstubAllGlobals();
	});

	it('says that streaming is off, and stops trying', async () => {
		serverAnswers(400, JSON.stringify({ error: 'Bad Request', details: 'log streamer is disabled' }));
		const { logStreamStore } = await import('./log-stream.js');
		logStreamStore.connect();
		await vi.advanceTimersByTimeAsync(60000);
		expect(get(logStreamStore).disabled).toBe(true);
		expect(get(logStreamStore).error).toContain('enable_log_streamer = true');
		expect(RefusedWebSocket.opened).toBe(1);
	});

	it.each([
		['another refusal', 400, 'Bad Request'],
		['a server that is away', 502, 'Bad Gateway']
	])('tries again after %s', async (_name, status, body) => {
		serverAnswers(status, body);
		const { logStreamStore } = await import('./log-stream.js');
		logStreamStore.connect();
		await vi.advanceTimersByTimeAsync(5000);
		expect(get(logStreamStore).disabled).toBe(false);
		expect(RefusedWebSocket.opened).toBeGreaterThan(1);
	});
});
