import { defineConfig } from 'astro/config';
import sitemap from '@astrojs/sitemap';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
	site: 'https://ghostlistener.pages.dev',
	// One URL per page, matching the canonical link, so the sitemap has no duplicates.
	trailingSlash: 'always',
	integrations: [sitemap()],
	vite: {
		plugins: [tailwindcss()]
	}
});
