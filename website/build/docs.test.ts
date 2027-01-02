import { cpSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { loadDocs } from './docs.ts';

const docsDir = fileURLToPath(new URL('../../docs', import.meta.url));

describe('loadDocs', () => {
    let testDocsDir: string;

    beforeEach(() => {
        testDocsDir = mkdtempSync(join(tmpdir(), 'openiga-docs-'));
        cpSync(docsDir, testDocsDir, { recursive: true });
    });

    afterEach(() => {
        rmSync(testDocsDir, { recursive: true });
    });

    it('turns links and names of other docs into links to their pages', () => {
        const html = renderSetupDoc(
            'See [drift](workflow_identity_drift.md#errors), `auth.md` and `egress`, not `GET`.',
        );

        expect(html).toContain('<a href="/docs/workflow-identity-drift#errors">drift</a>');
        expect(html).toContain('<a href="/docs/auth"><code>auth.md</code></a>');
        expect(html).toContain('<a href="/docs/egress"><code>egress</code></a>');
        expect(html).toContain('<code>GET</code>');
    });

    it('shows a link to a hidden doc as text', () => {
        expect(renderSetupDoc('See the [schema](database.md#indexes).')).toBe('<p>See the schema.</p>');
    });

    it('fails on a link to a doc that does not exist', () => {
        expect(() => renderSetupDoc('See [x](missing.md).')).toThrow('the link to missing.md does not match');
    });

    function renderSetupDoc(body: string): string | undefined {
        writeFileSync(join(testDocsDir, 'setup.md'), `---\nid: setup\ntitle: Setup\nsummary: Text.\n---\n\n${body}\n`);

        return loadDocs(testDocsDir).groups[0]?.pages[0]?.bodyHtml;
    }
});
