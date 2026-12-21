import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

const backend = process.env.RELO_BACKEND_URL ?? 'http://127.0.0.1:10101';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			preprocess: vitePreprocess(),
			alias: { $lib: 'src/lib' },
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	build: {
		rollupOptions: {
			checks: {
				pluginTimings: false
			}
		}
	},
	server: {
		proxy: {
			'/api': { target: backend, changeOrigin: false },
			'/healthz': { target: backend, changeOrigin: false }
		}
	}
});
