import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';
import { createContentPlugin } from './build/content-plugin.ts';
import { createDocsPlugin } from './build/docs-plugin.ts';

const contentDir = fileURLToPath(new URL('./content', import.meta.url));
const docsDir = fileURLToPath(new URL('../docs', import.meta.url));

export default defineConfig({
    base: './',
    plugins: [createContentPlugin(contentDir), createDocsPlugin(docsDir), react()],
    resolve: {
        dedupe: ['react', 'react-dom'],
        alias: {
            '@': fileURLToPath(new URL('./src', import.meta.url)),
        },
    },
});
