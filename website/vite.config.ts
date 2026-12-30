import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';
import { createContentPlugin } from './build/content-plugin.ts';

const contentDir = fileURLToPath(new URL('./content', import.meta.url));

export default defineConfig({
    base: './',
    plugins: [createContentPlugin(contentDir), react()],
    resolve: {
        dedupe: ['react', 'react-dom'],
        alias: {
            '@': fileURLToPath(new URL('./src', import.meta.url)),
        },
    },
});
