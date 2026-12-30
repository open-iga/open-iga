import { readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { createElement } from 'react';
import { renderToString } from 'react-dom/server';
import { App } from '../src/app.tsx';
import { loadWebsiteContent } from './content.ts';
import { buildLlmsText } from './llms-text.ts';
import { buildRobotsText, buildSitemap } from './seo.ts';

const contentDir = fileURLToPath(new URL('../content', import.meta.url));
const indexPath = fileURLToPath(new URL('../dist/index.html', import.meta.url));
const llmsPath = fileURLToPath(new URL('../dist/llms.txt', import.meta.url));
const robotsPath = fileURLToPath(new URL('../dist/robots.txt', import.meta.url));
const sitemapPath = fileURLToPath(new URL('../dist/sitemap.xml', import.meta.url));
const placeholder = '<div id="root"></div>';

const content = loadWebsiteContent(contentDir);
const markup = renderToString(createElement(App, { content }));
const html = readFileSync(indexPath, 'utf8');

if (!html.includes(placeholder)) {
    throw new Error(`dist/index.html is missing ${placeholder}.`);
}

writeFileSync(
    indexPath,
    html.replace(placeholder, () => `<div id="root">${markup}</div>`),
);
writeFileSync(llmsPath, buildLlmsText(contentDir, content));
writeFileSync(robotsPath, buildRobotsText(content.site));
writeFileSync(sitemapPath, buildSitemap(content.site));
