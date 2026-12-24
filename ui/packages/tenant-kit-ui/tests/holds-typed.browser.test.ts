import { beforeEach, describe, expect, it, onTestFinished } from 'vitest';
import { userEvent } from 'vitest/browser';
import { holdsTyped, once } from '../src/lib/index.js';
import { enhance, kit } from './app/kit.svelte.js';

/** A form with a field of `type`, which the person has used. */
async function filledIn(type = 'text', submit?: Parameters<typeof once>[0]) {
	const form = document.body.appendChild(document.createElement('form'));
	onTestFinished(() => form.remove());
	const field = document.createElement('input');
	field.type = type;
	form.append(field, Object.assign(document.createElement('button'), { textContent: 'Save' }));
	if (submit) enhance(form, once(submit));
	else form.addEventListener('submit', (event) => event.preventDefault());
	expect(holdsTyped()).toBe(false);
	if (type === 'checkbox') await userEvent.click(field);
	else await userEvent.type(field, 'lamp');
	expect(holdsTyped()).toBe(true);
	return { form, field, send: () => userEvent.click(form.querySelector('button')!) };
}

beforeEach(() => kit.reset());

describe('holdsTyped: what a reload would lose', () => {
	for (const type of ['text', 'password', 'checkbox'])
		it(`a ${type} field that the person has used, until its form has gone`, async () => {
			const { form } = await filledIn(type);
			form.remove();
			expect(holdsTyped()).toBe(false);
		});

	it('nothing that the page or the browser put there', async () => {
		const { field, form } = await filledIn();
		field.value = 'another lamp';
		expect(holdsTyped()).toBe(false);
		const password = document.createElement('input');
		password.type = 'password';
		form.append(password);
		password.value = 'saved';
		password.dispatchEvent(new Event('input', { bubbles: true }));
		expect(holdsTyped()).toBe(false);
	});

	it('a form of the page that sends itself holds it until the page empties the field: it may not be stored', async () => {
		const { field, send } = await filledIn();
		await send();
		expect(holdsTyped()).toBe(true);
		field.value = '';
		expect(holdsTyped()).toBe(false);
	});

	it('a form of once holds it until it is stored', async () => {
		const { send } = await filledIn('text', () => async () => {});
		kit.result = { type: 'failure', status: 400, data: {}, location: '' };
		await send();
		await expect.poll(() => kit.submissions.length).toBe(1);
		await new Promise((r) => setTimeout(r, 50));
		expect(holdsTyped()).toBe(true);
		kit.result = { type: 'success', status: 200, location: '' };
		await send();
		await expect.poll(holdsTyped).toBe(false);
	});
});
