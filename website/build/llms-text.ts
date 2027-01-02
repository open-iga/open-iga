import type { LinkItem, WebsiteContent } from '../src/content/types.ts';
import { readMarkdownBody } from './content.ts';

export function buildLlmsText(contentDir: string, content: WebsiteContent): string {
    const { site, hero, core, wasm, egress, workflow, drift, next, setupPrompt } = content;
    const modules = [...core.scene.modules, core.scene.database].map(({ name, detail }) => `- ${name}: ${detail}`);
    const layers = next.scene.layers.map(({ name, detail, status }) => {
        const label = detail ? `${name} (${detail})` : name;

        return `- ${label}: ${status}`;
    });

    const blocks = [
        `# ${site.title}`,
        `> ${site.description}`,
        readMarkdownBody(contentDir, 'hero.md'),
        hero.note,
        `## ${drift.title}`,
        readMarkdownBody(contentDir, 'drift.md'),
        drift.note,
        `## ${core.title}`,
        readMarkdownBody(contentDir, 'core.md'),
        modules.join('\n'),
        `## ${wasm.title}`,
        readMarkdownBody(contentDir, 'wasm.md'),
        `## ${egress.title}`,
        readMarkdownBody(contentDir, 'egress.md'),
        `## ${workflow.title}`,
        readMarkdownBody(contentDir, 'workflow.md'),
        `## ${next.title}`,
        readMarkdownBody(contentDir, 'next.md'),
        layers.join('\n'),
        `## ${site.buttons.promptLabel}`,
        setupPrompt,
        '## Links',
        [site.docsIndex, ...site.footer.links, next.secondaryAction].map(formatLink).join('\n'),
    ];

    return `${blocks.join('\n\n')}\n`;
}

function formatLink({ label, href }: LinkItem): string {
    return `- [${label}](${href})`;
}
