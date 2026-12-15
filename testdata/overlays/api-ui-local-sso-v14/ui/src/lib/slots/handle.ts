import type { Handle } from '@sveltejs/kit/hooks';

// Kit CI's overlay: answers /tenant-handle itself with the session's username, or anonymous. It is not a public path,
// so an anonymous answer shows the handle ran before the kit sends an anonymous visitor to /login.
export const handle: Handle = async ({ event, resolve }) => {
	if (event.url.pathname !== '/tenant-handle') return resolve(event);
	const user = await event.locals.user;
	return new Response(user?.username ?? 'anonymous', { headers: { 'content-type': 'text/plain' } });
};
