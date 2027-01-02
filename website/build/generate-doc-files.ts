import { mkdirSync, readdirSync, writeFileSync } from 'node:fs';

// TypeScript cannot read a folder. This gives it the file names in docs/, so content/docs.ts is type-safe.
const names = readdirSync(new URL('../../docs', import.meta.url))
    .filter((file) => file.endsWith('.md') && !file.startsWith('_'))
    .sort();
const outputDir = new URL('./generated/', import.meta.url);

mkdirSync(outputDir, { recursive: true });
writeFileSync(
    new URL('doc-files.ts', outputDir),
    `export type DocFile =\n${names.map((name) => `    | '${name}'`).join('\n')};\n`,
);
