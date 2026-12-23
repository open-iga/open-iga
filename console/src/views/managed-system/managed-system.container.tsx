import { PageWrapper } from '@/components/page-wrapper.tsx';
import { OnboardingSheet } from '@/views/managed-system/onboard/onboarding-sheet.tsx';
import { useQuery } from '@tanstack/react-query';
import { fetchClient } from '@/utils/openapi/client.ts';
import { DataTable, type DataTableColumn, type DataTableProps } from '@/design-system/components/ui/data-table.tsx';
import { useTranslation } from 'react-i18next';
import { useNavigate } from '@tanstack/react-router';
import { match, P } from 'ts-pattern';
import type { operations } from '@/utils/openapi/schema';

type ManagedSystem = operations['listManagedSystems']['responses'][200]['content']['application/json'][number];

const shortHash = (hash: string) => `${hash.slice(0, 12)}…${hash.slice(-4)}`;

export const ManagedSystemContainer = () => {
    const { t } = useTranslation();
    const navigate = useNavigate();
    const query = useQuery({
        queryKey: ['managed-systems'],
        queryFn: async () => {
            const { data, error } = await fetchClient.GET('/api/v1/managed-systems');
            if (error) throw new Error('list managed systems failed', { cause: error });
            return { data };
        },
    });

    const columns: DataTableColumn<ManagedSystem>[] = [
        { accessorKey: 'id', header: t('managedSystems.name'), meta: { hidden: true } },
        { accessorKey: 'name', header: t('managedSystems.name') },
        {
            accessorKey: 'connectorUrl',
            header: t('managedSystems.onboard.connectorUrl.name'),
            cell: ({ row }) => (
                <span
                    className="block max-w-72 truncate font-mono text-xs text-muted-foreground"
                    title={row.original.connectorUrl}
                >
                    {row.original.connectorUrl}
                </span>
            ),
        },
        {
            accessorKey: 'connectorHash',
            header: t('managedSystems.onboard.connectorHash.name'),
            cell: ({ row }) => (
                <code className="font-mono text-xs text-muted-foreground" title={row.original.connectorHash}>
                    {shortHash(row.original.connectorHash)}
                </code>
            ),
        },
        {
            accessorKey: 'createdAt',
            header: t('managedSystems.onboard.createAt'),
            cell: ({ row }) => (
                <span
                    className="block font-mono text-xs text-muted-foreground"
                    title={new Date(row.original.createdAt).toLocaleString()}
                >
                    {new Date(row.original.createdAt).toLocaleString()}
                </span>
            ),
        },
    ];

    const props = match<typeof query, DataTableProps<ManagedSystem>>(query)
        .with({ isLoading: true }, () => ({ status: 'loading', columns }))
        .with({ data: { data: P.when((t) => t === undefined || t?.length === 0) } }, () => ({
            status: 'noData',
            columns,
            emptyMessage: {
                name: t('managedSystems.emptyManagedSystem.name'),
                description: t('managedSystems.emptyManagedSystem.description'),
            },
        }))
        .with({ data: { data: P.not(undefined) } }, ({ data }) => ({
            status: 'data',
            data: data.data,
            columns,
            onRowClick: (row) => {
                navigate({ to: '/managed-systems/$id', params: { id: row.id } }).catch(() => {});
            },
        }))
        .otherwise(() => ({ status: 'error', columns, errorMessage: t('error.generic') }));

    return (
        <PageWrapper title={t('managedSystems.name')} description={t('managedSystems.description')}>
            <div className="flex flex-row-reverse">
                <OnboardingSheet />
            </div>
            <DataTable {...props} />
        </PageWrapper>
    );
};
