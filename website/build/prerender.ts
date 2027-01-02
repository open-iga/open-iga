import { mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { createElement, Fragment, type ReactNode } from 'react';
import { renderToString } from 'react-dom/server';
import { App } from '../src/app.tsx';
import { loadWebsiteContent } from './content.ts';
import { renderDocs } from './docs-html.ts';
import { loadDocs } from './docs.ts';
import { buildLlmsText } from './llms-text.ts';
import { buildRobotsText, buildSitemap } from './seo.ts';

const contentDir = fileURLToPath(new URL('../content', import.meta.url));
const docsDir = fileURLToPath(new URL('../../docs', import.meta.url));
const distDir = new URL('../dist/', import.meta.url);
const indexPath = fileURLToPath(new URL('../dist/index.html', import.meta.url));
const llmsPath = fileURLToPath(new URL('../dist/llms.txt', import.meta.url));
const robotsPath = fileURLToPath(new URL('../dist/robots.txt', import.meta.url));
const sitemapPath = fileURLToPath(new URL('../dist/sitemap.xml', import.meta.url));
const placeholder = '<div id="root"></div>';
const navigationPattern = /^docs-navigation-.*\.js$/;
const fontPattern = /^(inter|geist-mono)-latin-wght-normal-.*\.woff2$/;
const stylesheetPattern = /<link rel="stylesheet"[^>]*href="\.(\/assets\/[^"]+\.css)"/;

const content = loadWebsiteContent(contentDir);
const docs = loadDocs(docsDir);
const markup = renderToString(createElement(App, { content }));
const html = readFileSync(indexPath, 'utf8');

if (!html.includes(placeholder)) {
    throw new Error(`dist/index.html is missing ${placeholder}.`);
}

writeFileSync(
    indexPath,
    html.replace(placeholder, () => `<div id="root">${markup}</div>`),
);
const docsPaths = writeDocs();

writeFileSync(llmsPath, buildLlmsText(contentDir, content, docs));
writeFileSync(robotsPath, buildRobotsText(content.site));
writeFileSync(sitemapPath, buildSitemap(content.site, docsPaths));

function writeDocs(): string[] {
    const stylesheetHref = stylesheetPattern.exec(html)?.[1];

    if (!stylesheetHref) {
        throw new Error('dist/index.html is missing the stylesheet link.');
    }

    const pages = renderDocs(
        createElement(
            Fragment,
            null,
            ...createFontPreloads(),
            createElement('link', { rel: 'stylesheet', href: stylesheetHref }),
            createElement('script', { type: 'module', src: findAssets(navigationPattern, 1)[0] }),
        ),
    );

    mkdirSync(new URL('docs', distDir), { recursive: true });

    // Cloudflare serves docs/egress.html at /docs/egress.
    for (const [path, pageHtml] of pages) {
        writeFileSync(new URL(path.endsWith('/') ? `.${path}index.html` : `.${path}.html`, distDir), pageHtml);
    }

    return [...pages.keys()];
}

// Without a preload, the text first shows in a fallback font and then jumps.
function createFontPreloads(): ReactNode[] {
    return findAssets(fontPattern, 2).map((href) =>
        createElement('link', { rel: 'preload', as: 'font', type: 'font/woff2', href, crossOrigin: 'anonymous' }),
    );
}

function findAssets(pattern: RegExp, expectedCount: number): string[] {
    const files = readdirSync(new URL('assets', distDir)).filter((file) => pattern.test(file));

    if (files.length !== expectedCount) {
        throw new Error(`dist/assets: expected ${expectedCount} files for ${pattern.source}, found ${files.length}.`);
    }

    return files.map((file) => `/assets/${file}`);
}
