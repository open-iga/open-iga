import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { marked } from 'marked';
import { parse } from 'yaml';
import type {
    CoreContent,
    DriftContent,
    EgressContent,
    HeroContent,
    HeroStep,
    LinkItem,
    NamedDetail,
    NextContent,
    RoadmapLayer,
    SiteContent,
    StepStatus,
    WasmConnector,
    WasmContent,
    WebsiteContent,
    WorkflowContent,
    WorkflowStep,
} from '../src/content/types.ts';

type ParsedDocument = {
    frontmatter: Record<string, unknown>;
    body: string;
};

const FRONTMATTER_PATTERN = /^---\r?\n([\s\S]*?)\r?\n---\r?\n?([\s\S]*)$/;
const CONTENT_FILES = [
    'site.md',
    'hero.md',
    'core.md',
    'wasm.md',
    'egress.md',
    'workflow.md',
    'drift.md',
    'next.md',
    'setup-prompt.md',
] as const;

export function getContentFilePaths(contentDir: string): string[] {
    return CONTENT_FILES.map((file) => join(contentDir, file));
}

export function loadWebsiteContent(contentDir: string): WebsiteContent {
    return {
        site: parseSite(contentDir, 'site.md'),
        hero: parseHero(contentDir, 'hero.md'),
        core: parseCore(contentDir, 'core.md'),
        wasm: parseWasm(contentDir, 'wasm.md'),
        egress: parseEgress(contentDir, 'egress.md'),
        workflow: parseWorkflow(contentDir, 'workflow.md'),
        drift: parseDrift(contentDir, 'drift.md'),
        next: parseNext(contentDir, 'next.md'),
        setupPrompt: readRawFile(contentDir, 'setup-prompt.md').trim(),
    };
}

export function readMarkdownBody(contentDir: string, file: string): string {
    return parseDocument(contentDir, file).body;
}

function readRawFile(contentDir: string, file: string): string {
    return readFileSync(join(contentDir, file), 'utf8');
}

function parseDocument(contentDir: string, file: string): ParsedDocument {
    const raw = readRawFile(contentDir, file);
    const match = raw.match(FRONTMATTER_PATTERN);

    if (!match) {
        throw new Error(`${file}: missing YAML frontmatter block.`);
    }

    const parsed: unknown = parse(match[1] ?? '');

    if (!isRecord(parsed)) {
        throw new Error(`${file}: frontmatter must be a YAML mapping.`);
    }

    return {
        frontmatter: parsed,
        body: (match[2] ?? '').trim(),
    };
}

function renderMarkdownBody(file: string, body: string): string {
    if (!body) {
        throw new Error(`${file}: missing markdown body.`);
    }

    return marked.parse(body, { async: false }).trim();
}

function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function readObject(file: string, parent: Record<string, unknown>, key: string, prefix = ''): Record<string, unknown> {
    const path = prefix ? `${prefix}.${key}` : key;
    const value = parent[key];

    if (!isRecord(value)) {
        throw new Error(`${file}: missing or invalid object key "${path}".`);
    }

    return value;
}

function readString(file: string, parent: Record<string, unknown>, key: string, prefix = ''): string {
    const path = prefix ? `${prefix}.${key}` : key;
    const value = parent[key];

    if (typeof value !== 'string' || !value.trim()) {
        throw new Error(`${file}: missing or invalid string key "${path}".`);
    }

    return value;
}

function readOptionalString(
    file: string,
    parent: Record<string, unknown>,
    key: string,
    prefix = '',
): string | undefined {
    const value = parent[key];

    if (value === undefined) {
        return undefined;
    }

    return readString(file, parent, key, prefix);
}

function readArray(file: string, parent: Record<string, unknown>, key: string, prefix = ''): unknown[] {
    const path = prefix ? `${prefix}.${key}` : key;
    const value = parent[key];

    if (!Array.isArray(value) || value.length === 0) {
        throw new Error(`${file}: missing or empty list key "${path}".`);
    }

    return value;
}

function readEnum<T extends string>(
    file: string,
    parent: Record<string, unknown>,
    key: string,
    allowed: readonly T[],
    prefix: string,
): T {
    const value = readString(file, parent, key, prefix);
    const path = `${prefix}.${key}`;

    if (!allowed.includes(value as T)) {
        throw new Error(`${file}: invalid value "${value}" for "${path}". Expected ${allowed.join(' | ')}.`);
    }

    return value as T;
}

function readItemObject(file: string, item: unknown, path: string): Record<string, unknown> {
    if (!isRecord(item)) {
        throw new Error(`${file}: expected object at "${path}".`);
    }

    return item;
}

function readLink(file: string, parent: Record<string, unknown>, key: string, prefix = ''): LinkItem {
    const path = prefix ? `${prefix}.${key}` : key;
    const record = readObject(file, parent, key, prefix);

    return {
        label: readString(file, record, 'label', path),
        href: readString(file, record, 'href', path),
    };
}

function readLinks(file: string, parent: Record<string, unknown>, key: string, prefix = ''): LinkItem[] {
    const path = prefix ? `${prefix}.${key}` : key;

    return readArray(file, parent, key, prefix).map((item, index) => {
        const itemPath = `${path}[${index}]`;
        const record = readItemObject(file, item, itemPath);

        return {
            label: readString(file, record, 'label', itemPath),
            href: readString(file, record, 'href', itemPath),
        };
    });
}

function readNamedDetail(file: string, record: Record<string, unknown>, path: string): NamedDetail {
    return {
        name: readString(file, record, 'name', path),
        detail: readString(file, record, 'detail', path),
    };
}

function parseSite(contentDir: string, file: string): SiteContent {
    const { frontmatter } = parseDocument(contentDir, file);
    const buttons = readObject(file, frontmatter, 'buttons');
    const footer = readObject(file, frontmatter, 'footer');

    return {
        name: readString(file, frontmatter, 'name'),
        title: readString(file, frontmatter, 'title'),
        description: readString(file, frontmatter, 'description'),
        url: readString(file, frontmatter, 'url'),
        imageAlt: readString(file, frontmatter, 'imageAlt'),
        homeLabel: readString(file, frontmatter, 'homeLabel'),
        logoAlt: readString(file, frontmatter, 'logoAlt'),
        navLabel: readString(file, frontmatter, 'navLabel'),
        menuLabel: readString(file, frontmatter, 'menuLabel'),
        github: readLink(file, frontmatter, 'github'),
        docsIndex: readLink(file, frontmatter, 'docsIndex'),
        nav: readLinks(file, frontmatter, 'nav'),
        buttons: {
            copyPrompt: readString(file, buttons, 'copyPrompt', 'buttons'),
            copied: readString(file, buttons, 'copied', 'buttons'),
            promptLabel: readString(file, buttons, 'promptLabel', 'buttons'),
        },
        footer: {
            text: readString(file, footer, 'text', 'footer'),
            navLabel: readString(file, footer, 'navLabel', 'footer'),
            links: readLinks(file, footer, 'links', 'footer'),
        },
    };
}

function parseHero(contentDir: string, file: string): HeroContent {
    const { frontmatter, body } = parseDocument(contentDir, file);
    const scene = readObject(file, frontmatter, 'scene');
    const steps: HeroStep[] = readArray(file, scene, 'steps', 'scene').map((item, index) => {
        const path = `scene.steps[${index}]`;
        const record = readItemObject(file, item, path);

        return {
            text: readString(file, record, 'text', path),
            status: readEnum(file, record, 'status', ['done', 'active'] as const, path),
        };
    });

    return {
        title: readString(file, frontmatter, 'title'),
        bodyHtml: renderMarkdownBody(file, body),
        primaryAction: readLink(file, frontmatter, 'primaryAction'),
        note: readString(file, frontmatter, 'note'),
        scene: {
            agentLabel: readString(file, scene, 'agentLabel', 'scene'),
            status: readString(file, scene, 'status', 'scene'),
            command: readString(file, scene, 'command', 'scene'),
            steps,
        },
    };
}

function parseCore(contentDir: string, file: string): CoreContent {
    const { frontmatter, body } = parseDocument(contentDir, file);
    const scene = readObject(file, frontmatter, 'scene');
    const modules = readArray(file, scene, 'modules', 'scene').map((item, index) => {
        const path = `scene.modules[${index}]`;

        return readNamedDetail(file, readItemObject(file, item, path), path);
    });
    const database = readObject(file, scene, 'database', 'scene');

    return {
        title: readString(file, frontmatter, 'title'),
        bodyHtml: renderMarkdownBody(file, body),
        scene: {
            title: readString(file, scene, 'title', 'scene'),
            subtitle: readString(file, scene, 'subtitle', 'scene'),
            modules,
            database: readNamedDetail(file, database, 'scene.database'),
        },
    };
}

function parseWasm(contentDir: string, file: string): WasmContent {
    const { frontmatter, body } = parseDocument(contentDir, file);
    const scene = readObject(file, frontmatter, 'scene');
    const connectors: WasmConnector[] = readArray(file, scene, 'connectors', 'scene').map((item, index) => {
        const path = `scene.connectors[${index}]`;
        const record = readItemObject(file, item, path);

        return {
            name: readString(file, record, 'name', path),
            label: readString(file, record, 'label', path),
        };
    });

    return {
        title: readString(file, frontmatter, 'title'),
        bodyHtml: renderMarkdownBody(file, body),
        scene: {
            coreLabel: readString(file, scene, 'coreLabel', 'scene'),
            sandboxLabel: readString(file, scene, 'sandboxLabel', 'scene'),
            connectors,
        },
    };
}

function parseEgress(contentDir: string, file: string): EgressContent {
    const { frontmatter, body } = parseDocument(contentDir, file);
    const scene = readObject(file, frontmatter, 'scene');
    const connector = readObject(file, scene, 'connector', 'scene');
    const blocked = readArray(file, scene, 'blocked', 'scene').map((item, index) => {
        if (typeof item !== 'string' || !item.trim()) {
            throw new Error(`${file}: missing or invalid string key "scene.blocked[${index}]".`);
        }

        return item;
    });

    return {
        title: readString(file, frontmatter, 'title'),
        bodyHtml: renderMarkdownBody(file, body),
        scene: {
            destination: readString(file, scene, 'destination', 'scene'),
            gateLabel: readString(file, scene, 'gateLabel', 'scene'),
            wallLabel: readString(file, scene, 'wallLabel', 'scene'),
            connector: {
                name: readString(file, connector, 'name', 'scene.connector'),
                declared: readString(file, connector, 'declared', 'scene.connector'),
            },
            allowed: readString(file, scene, 'allowed', 'scene'),
            blocked,
        },
    };
}

function parseWorkflow(contentDir: string, file: string): WorkflowContent {
    const { frontmatter, body } = parseDocument(contentDir, file);
    const scene = readObject(file, frontmatter, 'scene');
    const allowedStatuses: readonly StepStatus[] = ['done', 'active', 'pending'];
    const steps: WorkflowStep[] = readArray(file, scene, 'steps', 'scene').map((item, index) => {
        const path = `scene.steps[${index}]`;
        const record = readItemObject(file, item, path);

        return {
            name: readString(file, record, 'name', path),
            detail: readString(file, record, 'detail', path),
            status: readEnum(file, record, 'status', allowedStatuses, path),
        };
    });

    return {
        title: readString(file, frontmatter, 'title'),
        bodyHtml: renderMarkdownBody(file, body),
        scene: { steps },
    };
}

function parseDrift(contentDir: string, file: string): DriftContent {
    const { frontmatter, body } = parseDocument(contentDir, file);
    const scene = readObject(file, frontmatter, 'scene');

    return {
        title: readString(file, frontmatter, 'title'),
        bodyHtml: renderMarkdownBody(file, body),
        note: readString(file, frontmatter, 'note'),
        scene: {
            callout: readString(file, scene, 'callout', 'scene'),
            detail: readString(file, scene, 'detail', 'scene'),
        },
    };
}

function parseNext(contentDir: string, file: string): NextContent {
    const { frontmatter, body } = parseDocument(contentDir, file);
    const scene = readObject(file, frontmatter, 'scene');
    const layers: RoadmapLayer[] = readArray(file, scene, 'layers', 'scene').map((item, index) => {
        const path = `scene.layers[${index}]`;
        const record = readItemObject(file, item, path);
        const detail = readOptionalString(file, record, 'detail', path);
        const layer: RoadmapLayer = {
            name: readString(file, record, 'name', path),
            status: readString(file, record, 'status', path),
        };

        if (detail !== undefined) {
            layer.detail = detail;
        }

        return layer;
    });

    return {
        title: readString(file, frontmatter, 'title'),
        bodyHtml: renderMarkdownBody(file, body),
        primaryAction: readLink(file, frontmatter, 'primaryAction'),
        secondaryAction: readLink(file, frontmatter, 'secondaryAction'),
        scene: {
            layers,
            moreLabel: readString(file, scene, 'moreLabel', 'scene'),
        },
    };
}
