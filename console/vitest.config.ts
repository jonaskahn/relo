import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { fileURLToPath } from 'node:url';

export default defineConfig({
	plugins: [svelte()],
	resolve: {
		alias: {
			$lib: fileURLToPath(new URL('./src/lib', import.meta.url)),
			'$app/navigation': fileURLToPath(new URL('./src/test/app-navigation.ts', import.meta.url)),
			'$app/state': fileURLToPath(new URL('./src/test/app-state.ts', import.meta.url))
		}
	},
	test: {
		include: ['src/**/*.test.ts'],
		coverage: {
			provider: 'v8',
			reporter: ['text', 'json-summary'],
			include: ['src/lib/**/*.ts', 'src/routes/**/+page.ts'],
			exclude: ['src/**/*.test.ts', 'src/lib/i18n/locales/**'],
			thresholds: { lines: 90, functions: 90, statements: 90, branches: 90 }
		}
	}
});
