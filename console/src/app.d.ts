declare global {
	namespace App {}

	interface Window {
		__reloLanguage?: string;
		__reloAppearance?: { theme: string; accent: string };
	}
}

export {};
