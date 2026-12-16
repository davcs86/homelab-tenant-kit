import { redirect } from '@sveltejs/kit';
import { server } from '../../../../../lib/server/api.js';
import type { RequestHandler } from './$types';

// Kit CI's overlay (testdata/overlays/README.md): an invitation page has the person prove who they are at the
// provider through the kit's tenant purpose (spec 2026-12-09 G26), and come back to it with sealed claims. POST only:
// a form on the page starts it.
export const POST: RequestHandler = async (event) => {
	const page = `/invite/${encodeURIComponent(event.params.token)}/sso`;
	const { oidc } = server();
	const to = oidc ? await oidc.start(event, { tenant: 'invite' }, page) : null;
	if (to === null) redirect(303, `${page}?sso=unavailable`);
	redirect(303, to, { external: true });
};
