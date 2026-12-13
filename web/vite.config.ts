import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		sveltekit({
			compilerOptions: {
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// Plain files that the berth binary embeds. Pages with a variable path
			// are not prerendered and start from 200.html.
			adapter: adapter({ pages: '../internal/web/dist', fallback: '200.html' }),
			csp: {
				mode: 'hash',
				directives: {
					'default-src': ['none'],
					'script-src': ['self'],
					'style-src': ['self', 'unsafe-inline', 'https://fonts.googleapis.com'],
					'font-src': ['https://fonts.gstatic.com'],
					'img-src': ['self', 'data:'],
					'connect-src': ['self'],
					'base-uri': ['none'],
					'form-action': ['self']
				}
			}
		})
	],
	// `npm run dev` talks to a real berth: ssh -L 7420:127.0.0.1:7420 your-server
	server: { proxy: { '/api': 'http://127.0.0.1:7420' } }
});
