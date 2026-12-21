class PaletteState {
	/** The one flag the top bar, the keyboard hook and the palette itself all read and set. */
	value = $state(false);
}

/** The one flag the top bar, the keyboard hook and the palette itself all read and set. */
export const paletteOpen = new PaletteState();
