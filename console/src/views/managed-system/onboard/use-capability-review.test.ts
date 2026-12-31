import { renderHook } from '@testing-library/react';
import { useCapabilityReview } from './use-capability-review.ts';
import type { ConnectorSpec, Operation } from './types.ts';

const operation = (url: string): Operation => ({
    description: 'operation',
    endpoints: [{ method: 'GET', url, description: 'endpoint' }],
    config: [],
});

const baseSpec = {
    name: 'connector',
    description: 'connector',
    config: [{ name: 'CLIENT_ID', description: 'client id', required: true }],
    allowedDomains: ['example.com'],
};

describe('useCapabilityReview', () => {
    it('should show only identity operations for a source connector', () => {
        const spec: ConnectorSpec = {
            ...baseSpec,
            type: 'source',
            identities: { employee: { list: operation('https://api.personio.de/v2/persons') } },
        };

        const { result } = renderHook(() => useCapabilityReview(spec));

        expect(result.current.sections).toEqual([{ id: 'identities', groups: spec.identities }]);
        expect(result.current.counts).toEqual({ operations: 1, endpoints: 1, configs: 1 });
    });

    it('should show only account actions and entitlements for a sink connector', () => {
        const spec: ConnectorSpec = {
            ...baseSpec,
            type: 'sink',
            actions: { user: { create: operation('https://iam.amazonaws.com/') } },
            entitlements: {
                group: {
                    grant: operation('https://iam.amazonaws.com/'),
                    revoke: operation('https://iam.amazonaws.com/'),
                },
            },
        };

        const { result } = renderHook(() => useCapabilityReview(spec));

        expect(result.current.sections.map((section) => section.id)).toEqual(['accountActions', 'entitlements']);
        expect(result.current.counts).toEqual({ operations: 3, endpoints: 3, configs: 1 });
    });

    it('should leave out a section without operations', () => {
        const spec: ConnectorSpec = {
            ...baseSpec,
            type: 'sink',
            actions: { user: { list: operation('https://iam.amazonaws.com/') } },
        };

        const { result } = renderHook(() => useCapabilityReview(spec));

        expect(result.current.sections).toEqual([{ id: 'accountActions', groups: spec.actions }]);
        expect(result.current.counts).toEqual({ operations: 1, endpoints: 1, configs: 1 });
    });
});
