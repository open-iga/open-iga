import { resolve, sep } from 'node:path';
import { createElement, Fragment } from 'react';
import type { Plugin } from 'vite';

const CONFIG_FILE = '/website/content/docs.ts';
const RENDER_MODULE = '/build/docs-html.ts';
const STYLESHEET = '/src/styles/index.css';
const NAVIGATION_MODULE = '/src/docs-navigation.ts';
const RELOAD_MODULE = '/@vite/client';

/** Serves the docs pages in the dev server. The build writes them in prerender.ts. */
export function createDocsPlugin(docsDir: string): Plugin {
    const absoluteDir = resolve(docsDir);

    return {
        name: 'website-docs',
        apply: 'serve',
        configureServer(server) {
            server.watcher.add(absoluteDir);
            server.watcher.on('change', (file) => {
                if (file.startsWith(absoluteDir + sep) || file.endsWith(CONFIG_FILE)) {
                    server.ws.send({ type: 'full-reload' });
                }
            });

            server.middlewares.use((request, response, next) => {
                const path = request.url?.split('?')[0] ?? '';

                if (path !== '/docs' && !path.startsWith('/docs/')) {
                    next();

                    return;
                }

                server
                    .ssrLoadModule(RENDER_MODULE)
                    .then((module) => {
                        const { renderDocs } = module as typeof import('./docs-html.ts');
                        const assets = createElement(
                            Fragment,
                            null,
                            createElement('link', { rel: 'stylesheet', href: STYLESHEET }),
                            createElement('script', { type: 'module', src: RELOAD_MODULE }),
                            createElement('script', { type: 'module', src: NAVIGATION_MODULE }),
                        );
                        const html = renderDocs(assets).get(path === '/docs' ? '/docs/' : path);

                        response.statusCode = html ? 200 : 404;
                        response.setHeader('Content-Type', 'text/html; charset=utf-8');
                        response.end(html ?? 'Not found');
                    })
                    .catch(next);
            });
        },
    };
}
