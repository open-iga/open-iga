import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterEach, describe, expect, it } from 'vitest';
import { loadWebsiteContent } from './content.ts';

const contentDir = fileURLToPath(new URL('../content', import.meta.url));
const tempDirs: string[] = [];

function createTempContentDir(): string {
    const dir = mkdtempSync(join(tmpdir(), 'open-iga-website-content-'));
    cpSync(contentDir, dir, { recursive: true });
    tempDirs.push(dir);

    return dir;
}

afterEach(() => {
    while (tempDirs.length > 0) {
        const dir = tempDirs.pop();

        if (dir) {
            rmSync(dir, { recursive: true, force: true });
        }
    }
});

describe('loadWebsiteContent', () => {
    it('loads all markdown content files into the typed object', () => {
        const content = loadWebsiteContent(contentDir);

        expect(content.site.nav.length).toBeGreaterThan(0);
        expect(content.hero.title).not.toBe('');
        expect(content.hero.bodyHtml).toContain('<p>');
        expect(content.core.scene.modules.length).toBeGreaterThan(0);
        expect(content.egress.scene.blocked.length).toBeGreaterThan(0);
        expect(content.next.scene.layers.length).toBeGreaterThan(0);
    });

    it('fails with the file name and key when a required key is missing', () => {
        const tempDir = createTempContentDir();
        const driftPath = join(tempDir, 'drift.md');
        const original = readFileSync(driftPath, 'utf8');

        writeFileSync(driftPath, original.replace(/^ *callout:.*\n/m, ''));

        expect(() => loadWebsiteContent(tempDir)).toThrow(/drift\.md.*scene\.callout/);
    });

    it('keeps the setup prompt text exact without converting it to HTML', () => {
        const content = loadWebsiteContent(contentDir);
        const expected = readFileSync(join(contentDir, 'setup-prompt.md'), 'utf8').trim();

        expect(content.setupPrompt).toBe(expected);
        expect(content.setupPrompt).not.toContain('<p>');
    });
});
