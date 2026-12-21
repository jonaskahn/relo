function createSession() {
	let loginRequired = $state(true);

	return {
		get loginRequired() {
			return loginRequired;
		},
		setLoginRequired(next: boolean) {
			loginRequired = next;
		}
	};
}

/** The shell's sign-in state. */
export const session = createSession();
