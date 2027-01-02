import type { ReactNode } from 'react';
import type { DocPage, DocsContent, SiteContent } from '../content/types.ts';
import { Footer } from './footer.tsx';
import { Header } from './header.tsx';

type DocsPageProps = {
    site: SiteContent;
    docs: DocsContent;
    imageUrl: string;
    /** The links to the styles, the fonts and the script. */
    assets: ReactNode;
    /** The index page has no doc. */
    page?: DocPage | undefined;
};

export const DOCS_INDEX_HREF = '/docs/';

export function DocsPage({ site, docs, imageUrl, assets, page }: DocsPageProps) {
    const title = page ? `${page.title} | ${docs.title}` : docs.title;
    const description = page?.description ?? docs.description;
    const url = new URL(page?.href ?? DOCS_INDEX_HREF, site.url).href;

    return (
        <html lang="en" className="docs-root">
            <head>
                <meta charSet="UTF-8" />
                <meta name="viewport" content="width=device-width, initial-scale=1.0" />
                <title>{title}</title>
                <meta name="description" content={description} />
                <link rel="canonical" href={url} />
                <link rel="icon" type="image/png" sizes="192x192" href="/favicon.png" />
                <link rel="icon" type="image/svg+xml" href="/favicon.svg" />
                {assets}
                <meta property="og:type" content="article" />
                <meta property="og:site_name" content={site.name} />
                <meta property="og:title" content={title} />
                <meta property="og:description" content={description} />
                <meta property="og:url" content={url} />
                <meta property="og:image" content={imageUrl} />
                <meta property="og:image:alt" content={site.imageAlt} />
                <meta name="twitter:card" content="summary_large_image" />
            </head>
            <body>
                <div className="page">
                    <Header site={toDocsSite(site)} homeHref="/" />
                    <div className="docs">
                        <details className="docs-menu">
                            <summary>{docs.navLabel}</summary>
                            <DocsNav docs={docs} currentHref={page?.href ?? DOCS_INDEX_HREF} />
                        </details>
                        <div className="docs-sidebar">
                            <DocsNav docs={docs} currentHref={page?.href ?? DOCS_INDEX_HREF} />
                        </div>
                        <main className="docs-main">{page ? <Article page={page} /> : <Index docs={docs} />}</main>
                    </div>
                    <Footer footer={site.footer} />
                </div>
            </body>
        </html>
    );
}

function Article({ page }: { page: DocPage }) {
    return (
        <article>
            <h1 className="docs-title" tabIndex={-1}>
                {page.title}
            </h1>
            <p className="docs-lead" dangerouslySetInnerHTML={{ __html: page.summaryHtml }} />
            <div className="docs-body" dangerouslySetInnerHTML={{ __html: page.bodyHtml }} />
        </article>
    );
}

function Index({ docs }: { docs: DocsContent }) {
    return (
        <>
            <h1 className="docs-title" tabIndex={-1}>
                {docs.title}
            </h1>
            <p className="docs-lead">{docs.description}</p>
            <p className="docs-note">
                {docs.offlineNote.text} <code>{docs.offlineNote.command}</code>
            </p>
            {docs.groups.map(({ label, pages }) => (
                <section key={label} className="docs-group">
                    <h2>{label}</h2>
                    {pages.map(({ href, title, summaryHtml }) => (
                        <div key={href} className="docs-entry">
                            <h3>
                                <a href={href}>{title}</a>
                            </h3>
                            <p dangerouslySetInnerHTML={{ __html: summaryHtml }} />
                        </div>
                    ))}
                </section>
            ))}
        </>
    );
}

function DocsNav({ docs, currentHref }: { docs: DocsContent; currentHref: string }) {
    return (
        <nav className="docs-nav" aria-label={docs.navLabel}>
            <a href={DOCS_INDEX_HREF} aria-current={currentHref === DOCS_INDEX_HREF ? 'page' : undefined}>
                {docs.indexLabel}
            </a>
            {docs.groups.map(({ label, pages }) => (
                <div key={label}>
                    <p>{label}</p>
                    {pages.map(({ href, title }) => (
                        <a key={href} href={href} aria-current={href === currentHref ? 'page' : undefined}>
                            {title}
                        </a>
                    ))}
                </div>
            ))}
        </nav>
    );
}

// The sections are on the home page, so "#drift" becomes "/#drift".
function toDocsSite(site: SiteContent): SiteContent {
    const nav = site.nav.map(({ label, href }) => ({ label, href: href.startsWith('#') ? `/${href}` : href }));

    return { ...site, nav };
}
