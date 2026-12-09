import { getContext, setContext } from 'svelte';

export type RadioGroupContext = {
	readonly name: string;
	readonly value: string;
	readonly disabled: boolean;
	select(value: string): void;
};

const KEY = Symbol('tenant-kit-ui radio group');

export function setRadioGroup(context: RadioGroupContext): void {
	setContext(KEY, context);
}

export function getRadioGroup(): RadioGroupContext {
	const context = getContext<RadioGroupContext | undefined>(KEY);
	if (!context) throw new Error('RadioGroup.Item must be inside a RadioGroup.Root');
	return context;
}
