import { createServer, type IncomingMessage, type ServerResponse } from 'node:http';
import type { AddressInfo, Server } from 'node:net';
import { onTestFinished } from 'vitest';

/** An API that reads the whole request, which it may then have done, and answers through `answer`. */
export async function readsThen(
	answer: (req: IncomingMessage, res: ServerResponse) => void
): Promise<{ baseUrl: string; read: string[] }> {
	const read: string[] = [];
	const server = createServer((req, res) => {
		req.resume();
		req.on('end', () => {
			read.push(req.url ?? '');
			answer(req, res);
		});
	});
	const baseUrl = await listen(server);
	onTestFinished(() => void server.close());
	return { baseUrl, read };
}

/** The connection breaks before its answer: closed, reset, or in the middle of the body. */
export const BROKEN: Record<string, (req: IncomingMessage, res: ServerResponse) => void> = {
	closed: (req) => req.socket.destroy(),
	reset: (req) => req.socket.resetAndDestroy(),
	'cut off in the body': (_, res) => {
		res.writeHead(200, { 'content-type': 'application/json', 'content-length': '100' });
		res.write('{"user":', () => res.socket?.destroy());
	}
};

/** An address where nothing listens. */
export async function nothingListens(): Promise<string> {
	const server = createServer();
	const baseUrl = await listen(server);
	await new Promise((resolve) => server.close(resolve));
	return baseUrl;
}

async function listen(server: Server): Promise<string> {
	await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
	return `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
}
