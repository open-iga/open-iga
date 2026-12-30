import { resolve } from 'node:path';
import type { Plugin } from 'vite';
import { getContentFilePaths, loadWebsiteContent } from './content.ts';
import { buildSeoTags } from './seo.ts';

const VIRTUAL_ID = 'virtual:website-content';
const RESOLVED_ID = `\0${VIRTUAL_ID}`;

export function createContentPlugin(contentDir: string): Plugin {
    const absoluteDir = resolve(contentDir);
    const contentFiles = new Set(getContentFilePaths(absoluteDir));

    return {
        name: 'website-content',
        resolveId(id) {
            if (id === VIRTUAL_ID) {
                return RESOLVED_ID;
            }
        },
        load(id) {
            if (id !== RESOLVED_ID) {
                return;
            }

            for (const file of contentFiles) {
                this.addWatchFile(file);
            }

            const content = loadWebsiteContent(absoluteDir);

            return `export default ${JSON.stringify(content)};`;
        },
        transformIndexHtml(html) {
            const { site } = loadWebsiteContent(absoluteDir);

            const filledHtml = html
                .replaceAll('%SITE_TITLE%', escapeHtml(site.title))
                .replaceAll('%SITE_DESCRIPTION%', escapeHtml(site.description))
                .replaceAll('%SITE_URL%', escapeHtml(site.url));

            return { html: filledHtml, tags: buildSeoTags(site) };
        },
        handleHotUpdate({ file, server }) {
            if (!contentFiles.has(resolve(file))) {
                return;
            }

            const mod = server.moduleGraph.getModuleById(RESOLVED_ID);

            if (mod) {
                server.moduleGraph.invalidateModule(mod);
            }

            server.ws.send({ type: 'full-reload' });

            return [];
        },
    };
}

function escapeHtml(value: string): string {
    return value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
}
