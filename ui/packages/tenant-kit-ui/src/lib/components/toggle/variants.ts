/** The 44 px chip of a Toggle and a ToggleGroup item; pressed is the accent fill, a primary border and 600. */
export const toggleClass =
	"inline-flex min-h-(--target-min) max-w-full shrink-0 items-center justify-center gap-1.5 rounded-(--radius-input) border border-border bg-card px-3.5 py-1.5 text-center text-(length:--font-size-secondary) font-medium wrap-break-word text-card-foreground disabled:pointer-events-none disabled:opacity-50 data-[state=on]:border-primary data-[state=on]:bg-accent data-[state=on]:font-(--control-weight) data-[state=on]:text-accent-foreground [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4";

/** The chip pressed, on any element: toggleClass with the pressed look applied, not left to data-state. */
const pressedClass =
	"inline-flex min-h-(--target-min) max-w-full shrink-0 items-center justify-center gap-1.5 rounded-(--radius-input) border border-primary bg-accent px-3.5 py-1.5 text-center text-(length:--font-size-secondary) font-(--control-weight) wrap-break-word text-accent-foreground disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4";

/**
 * The chip's classes for an element that is not a Toggle, such as a GET filter's link (PATTERNS P4 without
 * JavaScript): pressed draws the pressed look. Mark the state as well (aria-current or aria-pressed) and, as a pressed
 * chip does, show a check before the label so the state is not colour only.
 */
export function toggleVariants({ pressed = false }: { pressed?: boolean } = {}): string {
	return pressed ? pressedClass : toggleClass;
}
