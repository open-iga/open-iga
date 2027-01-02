import type { DocFile } from '../build/generated/doc-files.ts';

export type DocEntry =
    { group: (typeof docGroups)[number]; hidden?: never } | { hidden: (typeof hiddenReasons)[number]; group?: never };

/** The groups of the menu, in this order. */
export const docGroups = ['Start', 'Connectors', 'Security'] as const;

/** Before a release, move the "unreleased" docs to a group. An "internal" doc stays hidden. */
export const hiddenReasons = ['internal', 'unreleased'] as const;

/** Every file in ../docs needs an entry. The order here is the order in the menu. */
export const docEntries: Record<DocFile, DocEntry> = {
    'setup.md': { group: 'Start' },
    'workflow_identity_drift.md': { group: 'Start' },

    'connector_onboarding.md': { group: 'Connectors' },
    'connector_cli.md': { group: 'Connectors' },

    'egress.md': { group: 'Security' },
    'connector_runtime.md': { group: 'Security' },
    'auth.md': { group: 'Security' },

    'database.md': { hidden: 'internal' },
    'workflow_account_discovery.md': { hidden: 'internal' },
    'workflow_discovery.md': { hidden: 'internal' },
    'workflow_identity_sync.md': { hidden: 'internal' },
};

export const docsText = {
    title: 'OpenIGA documentation',
    description:
        'How OpenIGA works, for people and LLMs. Set it up, find accounts of people who left, and see what a connector can and cannot do.',
    offlineNote: {
        text: 'These docs also ship inside the CLI, so LLMs can read them completely offline:',
        command: 'open-iga docs',
    },
    navLabel: 'Documentation',
    indexLabel: 'All docs',
} as const;
