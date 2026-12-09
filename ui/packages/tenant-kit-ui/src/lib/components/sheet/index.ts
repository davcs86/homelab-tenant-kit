import { Dialog as SheetPrimitive } from 'bits-ui';

export const Root = SheetPrimitive.Root;
export const Trigger = SheetPrimitive.Trigger;
export const Close = SheetPrimitive.Close;
export { default as Content, type SheetSide } from './sheet-content.svelte';
export { default as Header } from './sheet-header.svelte';
export { default as Footer } from './sheet-footer.svelte';
export { default as Title } from './sheet-title.svelte';
export { default as Description } from './sheet-description.svelte';
