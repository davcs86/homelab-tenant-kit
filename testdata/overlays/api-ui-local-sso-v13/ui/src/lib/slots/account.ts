import { fail } from '@sveltejs/kit';
import type { AccountSection } from '../account-sections.js';
import Nickname from './Nickname.svelte';
import WithRole from './WithRole.svelte';

export type { AccountSection };

// Kit CI's overlay (testdata/overlays/README.md): kit v1.4.2's account-section API. nickname has an action of its own,
// with a refusal; with-role stands in the left column, is shown to a person holding a role only, and has an action
// that answers 404 to anyone else.
export const sections: AccountSection[] = [
	{
		id: 'nickname',
		title: 'Nickname',
		component: Nickname,
		actions: {
			save: async (event) => {
				const nickname = (await event.request.formData()).get('nickname');
				if (typeof nickname !== 'string' || !nickname) return fail(400, { message: 'Enter a nickname' });
				return { saved: nickname };
			}
		}
	},
	{
		id: 'with-role',
		title: 'With a role',
		column: 'main',
		component: WithRole,
		visible: (user) => user.roles.length > 0,
		load: async (_event, api) => ({ username: (await api.session.whoAmI({})).user?.username ?? '' }),
		actions: { ping: async () => ({ pinged: true }) }
	}
];
