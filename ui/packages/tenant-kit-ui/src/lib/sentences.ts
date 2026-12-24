/**
 * The design system's fixed sentences (DESIGN §8.2 and §8.4, PATTERNS P7), one per event, so an app words an event one
 * way wherever it happens. `notSaved*` and `signedOut` are for a write; `offline`, `serverError` and `sessionEnded` for
 * what saves nothing.
 */
export const SENTENCES = {
	notSavedOffline: "No connection, so this wasn't saved. Try again when you're back online.",
	notSavedServerError:
		"Something went wrong on our side and this wasn't saved. Try again in a moment.",
	offline: "No connection. Try again when you're back online.",
	serverError: 'Something went wrong on our side. Try again in a moment.',
	noAnswer: "No answer. We can't tell whether it worked. Check before you try again.",
	noAnswerToken: 'If the token is in the list, revoke it and create another.',
	noAnswerPassword: 'If your current password is refused next time, the new one is already set.',
	notAccepted: 'What you entered was not accepted. Open the form and try again.',
	signedOut: "You've been signed out, so this wasn't saved. Sign in, then save again.",
	sessionEnded: "You've been signed out. Sign in, then try again.",
	someoneElse: 'Someone else is signed in on this device.',
	deletedElsewhere:
		"Someone deleted this entry, so it can't be saved. It's been removed from your list.",
	alreadySaved:
		'This was already saved, with the values from before your change. You can change it in the list.',
	tooManyAttempts: 'Too many attempts, try again in a minute',
	wrongCredentials: 'Incorrect username or password',
	passwordsDiffer: 'The passwords do not match'
} as const;
