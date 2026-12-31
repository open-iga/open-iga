import { match } from 'ts-pattern';
import type { ConnectorSpec, Operation } from './types.ts';

type OperationGroup = Record<string, Operation | undefined>;

export type OperationSection = {
    id: 'accountActions' | 'entitlements' | 'identities';
    groups: Record<string, OperationGroup>;
};

// Operations live under optional keys (create/enable/.../grant); drop the absent ones.
export const getDefinedOperations = (group: OperationGroup): [string, Operation][] =>
    Object.entries(group).filter((entry): entry is [string, Operation] => Boolean(entry[1]));

// A source connector only reads identities; a sink connector only provisions accounts and entitlements.
// The core leaves out the sections of the other type.
const getOperationSections = (spec: ConnectorSpec): OperationSection[] =>
    match(spec.type)
        .returnType<OperationSection[]>()
        .with('source', () => [{ id: 'identities', groups: spec.identities ?? {} }])
        .with('sink', () => [
            { id: 'accountActions', groups: spec.actions ?? {} },
            { id: 'entitlements', groups: spec.entitlements ?? {} },
        ])
        .exhaustive()
        .filter((section) => Object.keys(section.groups).length > 0);

const countOperations = (spec: ConnectorSpec, sections: OperationSection[]) => {
    const operations = sections
        .flatMap((section) => Object.values(section.groups))
        .flatMap((group) => getDefinedOperations(group).map(([, operation]) => operation));
    const configNames = new Set(
        [...spec.config, ...operations.flatMap((operation) => operation.config)].map((config) => config.name),
    );

    return {
        operations: operations.length,
        endpoints: operations.reduce((count, operation) => count + operation.endpoints.length, 0),
        configs: configNames.size,
    };
};

export const useCapabilityReview = (spec: ConnectorSpec) => {
    const sections = getOperationSections(spec);

    return { sections, counts: countOperations(spec, sections) };
};
