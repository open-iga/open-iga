import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { loadWebsiteContent } from './content.ts';
import { buildRobotsText, buildSeoTags, buildSitemap } from './seo.ts';

const { site } = loadWebsiteContent(fileURLToPath(new URL('../content', import.meta.url)));

describe('seo files', () => {
    it('uses absolute URLs of the site', () => {
        const testSite = { ...site, url: 'https://example.com/' };
        const image = buildSeoTags(testSite).find(({ attrs }) => attrs?.property === 'og:image');

        expect(buildRobotsText(testSite)).toContain('Sitemap: https://example.com/sitemap.xml');
        expect(buildSitemap(testSite)).toContain('<loc>https://example.com/</loc>');
        expect(buildSitemap(testSite, ['/docs/egress'])).toContain('<loc>https://example.com/docs/egress</loc>');
        expect(image?.attrs?.content).toBe('https://example.com/og-image.png');
    });

    it('writes structured data that cannot close its script tag', () => {
        const description = 'a </script> b';
        const script = buildSeoTags({ ...site, description }).find(({ tag }) => tag === 'script');

        expect(script?.children).not.toContain('</script>');
        expect(script?.children).toContain('a \\u003c/script> b');
    });
});
