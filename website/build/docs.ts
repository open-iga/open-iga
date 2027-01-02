import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { Marked, type Tokens } from 'marked';
import { docEntries, docGroups, docsText } from '../content/docs.ts';
import type { DocPage, DocsContent } from '../src/content/types.ts';

type DocSource = {
    file: string;
    id: string;
    title: string;
    summary: string;
    body: string;
};

const DOC_PATTERN = /^---\n([\s\S]*?)\n---\n([\s\S]*)$/;
const DOC_LINK_PATTERN = /^([a-z_]+\.md)(#.*)?$/;

export function loadDocs(docsDir: string): DocsContent {
    const entries = Object.entries(docEntries);
    const publicFiles = entries.filter(([, { group }]) => group).map(([file]) => file);
    const hiddenFiles = entries.filter(([, { hidden }]) => hidden).map(([file]) => file);
    const sources = publicFiles.map((file) => readDocSource(docsDir, file));
    const markdown = createDocsMarkdown(sources, hiddenFiles);
    const pages = sources.map((source) => buildDocPage(source, markdown));
    const { versionNote, ...text } = docsText;

    return {
        ...text,
        versionNoteHtml: markdown.parseInline(versionNote, { async: false }),
        groups: docGroups.map((label) => {
            const files = entries.filter(([, { group }]) => group === label).map(([file]) => file);

            return { label, pages: pages.filter(({ file }) => files.includes(file)) };
        }),
    };
}

function readDocSource(docsDir: string, file: string): DocSource {
    const [, header, body] = DOC_PATTERN.exec(readFileSync(join(docsDir, file), 'utf8')) ?? [];

    if (!header || !body?.trim()) {
        throw new Error(`docs/${file}: missing front matter or text.`);
    }

    return {
        file,
        id: readDocField(file, header, 'id'),
        title: readDocField(file, header, 'title'),
        summary: readDocField(file, header, 'summary'),
        body: body.trim(),
    };
}

// Not every summary is valid YAML: some start with a backtick or contain ": ".
function readDocField(file: string, header: string, key: string): string {
    const line = header.split('\n').find((text) => text.startsWith(`${key}: `));

    if (!line) {
        throw new Error(`docs/${file}: missing "${key}".`);
    }

    return line.slice(key.length + 2).trim();
}

function buildDocPage({ file, id, title, summary, body }: DocSource, markdown: Marked): DocPage {
    return {
        file,
        href: buildDocHref(id),
        title,
        summaryHtml: markdown.parseInline(summary, { async: false }),
        description: summary.replaceAll('`', ''),
        bodyHtml: markdown.parse(body, { async: false }).trim(),
    };
}

function buildDocHref(id: string): string {
    return `/docs/${id}`;
}

function createDocsMarkdown(sources: DocSource[], hiddenFiles: string[]): Marked {
    const hrefs = new Map(
        sources.flatMap(({ file, id }) => [
            [file, buildDocHref(id)],
            [id, buildDocHref(id)],
        ]),
    );

    return new Marked({
        walkTokens(token) {
            if (token.type === 'link') {
                replaceDocLink(token as Tokens.Link, hrefs, hiddenFiles);
            }
        },
        renderer: {
            heading({ tokens, depth, text }) {
                return `<h${depth} id="${toHeadingId(text)}">${this.parser.parseInline(tokens)}</h${depth}>\n`;
            },
            // The docs name other docs as code, for example `auth.md` or `connector-onboarding`.
            codespan({ text }) {
                const href = hrefs.get(text);

                return href ? `<a href="${href}"><code>${text}</code></a>` : false;
            },
            // A hidden doc has no page, so only the text of the link stays.
            link({ href, tokens }) {
                return hiddenFiles.includes(href.split('#')[0] ?? '') ? this.parser.parseInline(tokens) : false;
            },
        },
    });
}

function replaceDocLink(link: Tokens.Link, hrefs: Map<string, string>, hiddenFiles: string[]): void {
    const [, file, anchor = ''] = DOC_LINK_PATTERN.exec(link.href) ?? [];

    if (!file || hiddenFiles.includes(file)) {
        return;
    }

    const href = hrefs.get(file);

    if (!href) {
        throw new Error(`docs: the link to ${file} does not match a file in docs/.`);
    }

    link.href = `${href}${anchor}`;
}

function toHeadingId(text: string): string {
    return text
        .toLowerCase()
        .replaceAll(/[^a-z0-9]+/g, '-')
        .replaceAll(/^-|-$/g, '');
}
