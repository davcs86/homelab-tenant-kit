/**
 * The look of a text field (Input, Textarea): 16 px text, radius 8, the --input border on the background. Focus turns
 * the border --primary and adds a 3 px ring of it at 32 %, with no outline; aria-invalid turns the border
 * --destructive, and the field's message carries the meaning.
 */
export const fieldClass =
	'w-full min-w-0 rounded-(--radius-input) border border-input bg-background text-(length:--font-size-input) leading-[1.4] text-foreground shadow-xs placeholder:text-muted-foreground focus-visible:border-primary focus-visible:ring-3 focus-visible:ring-primary/32 focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive';
