import { toast } from 'svelte-sonner';
import { api } from './api';
import { CARD_MORPH_MS, captureCardBoxes, playCardMorph } from './card-layout-motion';
import { isHexColour } from './color';
import type { QuotaDisplay } from './types';

import {
	applySettings,
	loadSettings,
	saveSettings,
	watchSystemTheme,
	DEFAULT_SETTINGS,
	type Accent,
	type CardLayout,
	type ConsoleSettings,
	type ThemeChoice
} from './theme.svelte';

function createConsoleState() {
	const initial = loadSettings();
	let settings = $state<ConsoleSettings>(initial);
	// Appearance is what the daemon stores in config.toml: theme and accent,
	// which the shell also caches locally so it paints without a flash, and
	// how a quota chart reads, which only the daemon owns.
	type Appearance = { theme: ThemeChoice; accent: Accent; quota_display: QuotaDisplay };
	let quotaDisplay = $state<QuotaDisplay>('used');
	let appearanceQueue = Promise.resolve();
	let appearanceRevision = 0;
	let cardLayoutAnimating = $state(false);
	let cardLayoutAnimation: ReturnType<typeof setTimeout> | undefined;

	applySettings(initial);
	watchSystemTheme(() => {
		if (settings.theme === 'system') {
			applySettings(settings);
		}
	});

	function commit(next: ConsoleSettings) {
		settings = next;
		saveSettings(next);
		applySettings(next);
	}

	function showAppearance(next: Partial<Appearance>) {
		if (next.theme !== undefined || next.accent !== undefined) {
			settings = {
				...settings,
				theme: next.theme ?? settings.theme,
				accent: next.accent ?? settings.accent,
				customAccent:
					next.accent !== undefined && isHexColour(next.accent)
						? next.accent
						: settings.customAccent
			};
			applySettings(settings);
		}
		if (next.quota_display !== undefined) quotaDisplay = next.quota_display;
	}

	function saveAppearance(patch: Partial<Appearance>) {
		appearanceRevision++;
		const previous: Appearance = {
			theme: settings.theme,
			accent: settings.accent,
			quota_display: quotaDisplay
		};
		showAppearance(patch);
		appearanceQueue = appearanceQueue.then(async () => {
			try {
				await api('/settings/appearance', {
					method: 'PATCH',
					body: JSON.stringify(patch)
				});
			} catch (error) {
				if (patch.theme !== undefined && settings.theme === patch.theme) {
					showAppearance({ theme: previous.theme });
				}
				if (patch.accent !== undefined && settings.accent === patch.accent) {
					showAppearance({ accent: previous.accent });
				}
				if (patch.quota_display !== undefined && quotaDisplay === patch.quota_display) {
					showAppearance({ quota_display: previous.quota_display });
				}
				toast.error(error instanceof Error ? error.message : 'Could not save appearance');
			}
		});
		return appearanceQueue;
	}

	return {
		get settings() {
			return settings;
		},
		get appearanceRevision() {
			return appearanceRevision;
		},
		setTheme(theme: ThemeChoice) {
			return saveAppearance({ theme });
		},
		setAccent(accent: Accent) {
			if (isHexColour(accent)) {
				commit({ ...settings, customAccent: accent });
			}
			return saveAppearance({ accent });
		},
		setQuotaDisplay(quota_display: QuotaDisplay) {
			return saveAppearance({ quota_display });
		},
		useAppearance(appearance: Appearance, revision = appearanceRevision) {
			if (revision !== appearanceRevision) return;
			showAppearance(appearance);
		},
		async loadAppearance() {
			const revision = appearanceRevision;
			const saved = await api<{ appearance: Appearance }>('/settings');
			if (revision !== appearanceRevision) return;
			showAppearance(saved.appearance);
		},
		get quotaDisplay() {
			return quotaDisplay;
		},
		setSidebar(sidebar: ConsoleSettings['sidebar']) {
			commit({ ...settings, sidebar });
		},
		setCardLayout(cardLayout: CardLayout) {
			const before = captureCardBoxes();
			commit({ ...settings, cardLayout });
			cardLayoutAnimating = true;
			clearTimeout(cardLayoutAnimation);
			cardLayoutAnimation = setTimeout(() => (cardLayoutAnimating = false), CARD_MORPH_MS + 20);
			void playCardMorph(before);
		},
		get cardLayoutAnimating() {
			return cardLayoutAnimating;
		},
		reset() {
			commit({
				...structuredClone(DEFAULT_SETTINGS),
				theme: settings.theme,
				accent: settings.accent,
				customAccent: settings.customAccent
			});
		}
	};
}

/** The appearance and console settings the shell shares. */
export const consoleState = createConsoleState();
