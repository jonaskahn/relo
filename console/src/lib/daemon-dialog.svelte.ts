class DaemonDialog {
	/** The shell's daemon-management surface. */
	open = $state(false);

	/** show opens the dialog on the daemon the operator asked about. */
	show() {
		this.open = true;
	}
}

/** The shell's daemon-management surface. */
export const daemonDialog = new DaemonDialog();
