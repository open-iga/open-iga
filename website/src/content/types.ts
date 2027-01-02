export type LinkItem = {
    label: string;
    href: string;
};

export type StepStatus = 'done' | 'active' | 'pending';

export type SiteContent = {
    name: string;
    title: string;
    description: string;
    url: string;
    imageAlt: string;
    homeLabel: string;
    logoAlt: string;
    navLabel: string;
    menuLabel: string;
    github: LinkItem;
    docsIndex: LinkItem;
    nav: LinkItem[];
    buttons: {
        copyPrompt: string;
        copied: string;
        promptLabel: string;
    };
    footer: {
        text: string;
        navLabel: string;
        links: LinkItem[];
    };
};

export type HeroStep = {
    text: string;
    status: 'done' | 'active';
};

export type HeroContent = {
    title: string;
    bodyHtml: string;
    primaryAction: LinkItem;
    note: string;
    scene: {
        agentLabel: string;
        status: string;
        command: string;
        steps: HeroStep[];
    };
};

export type NamedDetail = {
    name: string;
    detail: string;
};

export type CoreContent = {
    title: string;
    bodyHtml: string;
    scene: {
        title: string;
        subtitle: string;
        modules: NamedDetail[];
        database: NamedDetail;
    };
};

export type WasmConnector = {
    name: string;
    label: string;
};

export type WasmContent = {
    title: string;
    bodyHtml: string;
    scene: {
        coreLabel: string;
        sandboxLabel: string;
        connectors: WasmConnector[];
    };
};

export type EgressContent = {
    title: string;
    bodyHtml: string;
    scene: {
        destination: string;
        gateLabel: string;
        wallLabel: string;
        connector: {
            name: string;
            declared: string;
        };
        allowed: string;
        blocked: string[];
    };
};

export type WorkflowStep = {
    name: string;
    detail: string;
    status: StepStatus;
};

export type WorkflowContent = {
    title: string;
    bodyHtml: string;
    scene: {
        steps: WorkflowStep[];
    };
};

export type DriftContent = {
    title: string;
    bodyHtml: string;
    note: string;
    scene: {
        callout: string;
        detail: string;
    };
};

export type RoadmapLayer = {
    name: string;
    detail?: string;
    status: string;
};

export type NextContent = {
    title: string;
    bodyHtml: string;
    primaryAction: LinkItem;
    secondaryAction: LinkItem;
    scene: {
        layers: RoadmapLayer[];
    };
};

export type WebsiteContent = {
    site: SiteContent;
    hero: HeroContent;
    core: CoreContent;
    wasm: WasmContent;
    egress: EgressContent;
    workflow: WorkflowContent;
    drift: DriftContent;
    next: NextContent;
    setupPrompt: string;
};

export type DocPage = {
    file: string;
    href: string;
    title: string;
    summaryHtml: string;
    description: string;
    bodyHtml: string;
};

export type DocGroup = {
    label: string;
    pages: DocPage[];
};

export type DocsContent = {
    title: string;
    description: string;
    navLabel: string;
    indexLabel: string;
    noteLabel: string;
    versionNoteHtml: string;
    groups: DocGroup[];
};
