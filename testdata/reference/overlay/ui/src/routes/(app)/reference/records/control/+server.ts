import { error, json } from '@sveltejs/kit';
import { control } from '../store.server.js';
import type { RequestHandler } from './$types';

// For the reference specs only: puts the record list in a known state ({ "state": "empty" | "seeded" | "fail-next" }).
// Signed in, as every page here is (hooks.server.ts).
export const POST: RequestHandler = async ({ request }) => {
	const body = (await request.json()) as { state?: unknown };
	if (typeof body.state !== 'string' || !control(body.state)) error(400, 'Unknown state');
	return json({ state: body.state });
};
