import { fileURLToPath } from 'node:url';
import { createElement, type ReactNode } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { DOCS_INDEX_HREF, DocsPage } from '../src/components/docs-page.tsx';
import { loadWebsiteContent } from './content.ts';
import { loadDocs } from './docs.ts';
import { buildImageUrl } from './seo.ts';

const contentDir = fileURLToPath(new URL('../content', import.meta.url));
const docsDir = fileURLToPath(new URL('../../docs', import.meta.url));

/** Returns the HTML of each docs page by its path. */
export function renderDocs(styles: ReactNode): Map<string, string> {
    const { site } = loadWebsiteContent(contentDir);
    const docs = loadDocs(docsDir);
    const pages = docs.groups.flatMap((group) => group.pages);

    return new Map(
        [undefined, ...pages].map((page) => {
            const element = createElement(DocsPage, { site, docs, imageUrl: buildImageUrl(site), styles, page });

            return [page?.href ?? DOCS_INDEX_HREF, `<!doctype html>${renderToStaticMarkup(element)}`];
        }),
    );
}
