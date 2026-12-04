import { sveltekit } from '@sveltejs/kit/vite';
import tailwind from '@tailwindcss/vite';
import { defineConfig } from 'vite';

const proxy = { '/api': { target: process.env.HUB_DEV_API || 'http://127.0.0.1:8080', changeOrigin: false } };

export default defineConfig({
  plugins: [tailwind(), sveltekit()],
  server: { proxy },
  preview: { proxy },
});
