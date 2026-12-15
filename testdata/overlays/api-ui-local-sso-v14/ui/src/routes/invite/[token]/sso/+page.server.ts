import { server } from '../../../../lib/server/api.js';
import type { PageServerLoad } from './$types';

// Kit CI's overlay: opens the claims the tenant purpose sealed for this page, once. A tenant hands them, with the
// invitation's token, to its own service-only RPC, which spends the token and admits the person in one transaction
// (useradmin.Admin.AdmitTx, session.Manager.CreateTx); this page only shows them.
export const load: PageServerLoad = (event) => {
	const claims = server().oidc?.claims(event, 'invite') ?? null;
	return {
		start: `/invite/${encodeURIComponent(event.params.token)}/sso/start`,
		reason: event.url.searchParams.get('sso'),
		proven: claims && { username: claims.preferred_username, groups: claims.groups }
	};
};
