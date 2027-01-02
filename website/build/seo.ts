import type { HtmlTagDescriptor } from 'vite';
import type { SiteContent } from '../src/content/types.ts';

const IMAGE_FILE = 'og-image.png';
const LICENSE_URL = 'https://www.apache.org/licenses/LICENSE-2.0';
const ALTERNATE_NAMES = ['Open IGA', 'open-iga'];
const OPERATING_SYSTEMS = 'Linux, macOS, Windows';
const PLUGINS_URL = 'https://github.com/open-iga/plugins';
const SDK_URL = 'https://www.npmjs.com/package/@open-iga/connector-sdk';

export function buildImageUrl(site: SiteContent): string {
    return new URL(IMAGE_FILE, site.url).href;
}

export function buildSeoTags(site: SiteContent): HtmlTagDescriptor[] {
    const imageUrl = buildImageUrl(site);

    return [
        createMeta('property', 'og:site_name', site.name),
        createMeta('property', 'og:image', imageUrl),
        createMeta('property', 'og:image:width', '1200'),
        createMeta('property', 'og:image:height', '630'),
        createMeta('property', 'og:image:alt', site.imageAlt),
        createMeta('name', 'twitter:card', 'summary_large_image'),
        {
            tag: 'script',
            attrs: { type: 'application/ld+json' },
            children: buildStructuredData(site, imageUrl),
            injectTo: 'head',
        },
    ];
}

export function buildRobotsText(site: SiteContent): string {
    return `User-agent: *\nAllow: /\n\nSitemap: ${new URL('sitemap.xml', site.url).href}\n`;
}

export function buildSitemap(site: SiteContent, paths: string[] = []): string {
    const urls = [site.url, ...paths.map((path) => new URL(path, site.url).href)];

    return `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${urls.map((url) => `    <url><loc>${url}</loc></url>`).join('\n')}
</urlset>
`;
}

function createMeta(key: 'name' | 'property', value: string, content: string): HtmlTagDescriptor {
    return { tag: 'meta', attrs: { [key]: value, content }, injectTo: 'head' };
}

function buildStructuredData(site: SiteContent, imageUrl: string): string {
    const data = {
        '@context': 'https://schema.org',
        '@graph': [
            { '@type': 'WebSite', name: site.name, alternateName: ALTERNATE_NAMES, url: site.url },
            {
                '@type': 'SoftwareApplication',
                name: site.name,
                alternateName: ALTERNATE_NAMES,
                description: site.description,
                url: site.url,
                image: imageUrl,
                applicationCategory: 'SecurityApplication',
                operatingSystem: OPERATING_SYSTEMS,
                license: LICENSE_URL,
                offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
                sameAs: [site.github.href, PLUGINS_URL, SDK_URL],
            },
        ],
    };

    // A "</script>" inside the content must not close the tag.
    return JSON.stringify(data).replaceAll('<', '\\u003c');
}
