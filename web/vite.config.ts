import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// SPA: Go serves index.html for every page route.
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	// In development, send API and sign-in calls to the Go server.
	server: {
		proxy: Object.fromEntries(
			['/api', '/login', '/callback', '/logout'].map((p) => [
				p,
				`http://127.0.0.1:${process.env.GHOST_PORT || '4467'}`
			])
		)
	}
});
