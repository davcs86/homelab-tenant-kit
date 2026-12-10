import { list } from './store.server.js';
import type { PageServerLoad } from './$types';

export const load: PageServerLoad = () => ({ items: list() });
