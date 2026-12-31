import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useQueryClient } from '@tanstack/react-query';
import { toast } from 'sonner';
import { match } from 'ts-pattern';
import { fetchClient } from '@/utils/openapi/client.ts';
import type { TenantInput } from '@/views/managed-system/onboard/use-managed-system-onboarding.ts';

export const useAddTenants = (systemId: string) => {
    const { t } = useTranslation();
    const queryClient = useQueryClient();
    const [busy, setBusy] = useState(false);

    const addTenants = async (tenants: TenantInput[]): Promise<boolean> => {
        if (tenants.length === 0) return false;
        setBusy(true);
        try {
            for (const tenant of tenants) {
                const { error, response } = await fetchClient.POST('/api/v1/managed-systems/{id}/tenant', {
                    params: { path: { id: systemId } },
                    body: { externalId: tenant.externalId, name: tenant.name },
                });
                if (error) {
                    const serverMessage = error.message;
                    match(response.status)
                        .with(422, () =>
                            toast.error(t('managedSystems.detail.tenantsPanel.addError'), {
                                description: serverMessage,
                            }),
                        )
                        .with(409, () =>
                            toast.error(
                                serverMessage ??
                                    t('managedSystems.detail.tenantsPanel.nameExists', { name: tenant.name }),
                            ),
                        )
                        .otherwise(() =>
                            toast.error(t('managedSystems.detail.tenantsPanel.addError'), {
                                description: serverMessage,
                            }),
                        );
                    return false;
                }
            }
            toast.success(t('managedSystems.detail.tenantsPanel.added', { count: tenants.length }));
            return true;
        } catch {
            toast.error(t('managedSystems.detail.tenantsPanel.addError'));
            return false;
        } finally {
            // Refresh even on a partial failure so successfully onboarded tenants show up
            await queryClient.invalidateQueries({ queryKey: ['managed-system-tenants', systemId] });
            setBusy(false);
        }
    };

    return { addTenants, busy };
};
