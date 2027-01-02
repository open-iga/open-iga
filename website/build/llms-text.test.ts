import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { loadWebsiteContent } from './content.ts';
import { loadDocs } from './docs.ts';
import { buildLlmsText } from './llms-text.ts';

const contentDir = fileURLToPath(new URL('../content', import.meta.url));
const docsDir = fileURLToPath(new URL('../../docs', import.meta.url));

describe('buildLlmsText', () => {
    it('contains every section title and the exact setup prompt', () => {
        const content = loadWebsiteContent(contentDir);
        const { core, wasm, egress, workflow, drift, next, setupPrompt } = content;
        const text = buildLlmsText(contentDir, content, loadDocs(docsDir));

        for (const section of [core, wasm, egress, workflow, drift, next]) {
            expect(text).toContain(`## ${section.title}`);
        }

        expect(text).toContain(setupPrompt);
        expect(text).toContain('](https://openiga.dev/docs/egress)');
        expect(text).not.toContain('<p>');
    });
});
