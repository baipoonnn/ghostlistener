import { defineConfig } from 'astro/config';
import sitemap from '@astrojs/sitemap';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
	site: 'https://baipoonnn.github.io',
	base: '/ghostlistener',
	// One URL per page, matching the canonical link, so the sitemap has no duplicates.
	trailingSlash: 'always',
	integrations: [sitemap()],
	vite: {
		plugins: [tailwindcss()]
	}
});
