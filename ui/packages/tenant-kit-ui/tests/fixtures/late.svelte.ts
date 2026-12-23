/** The page the late-answer harness is on, and the data its in-place form is filled from. */
export const late = $state({
	at: 'form' as 'form' | 'list' | 'own',
	/** Whether a save of the in-place form empties it, as SvelteKit's own update does. */
	reset: false,
	stored: { name: 'Sam', kind: 'a', daily: false }
});
