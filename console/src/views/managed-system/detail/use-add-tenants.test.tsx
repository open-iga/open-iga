import { useAddTenants } from './use-add-tenants.ts';
import { toast } from 'sonner';
import { mockHttpHandlers, mockServer } from '@/test-utils/msw.ts';
import { HttpResponse } from 'msw';
import { act, renderHook } from '@testing-library/react';
import { Wrapper } from '@/test-utils/common-wrappers.tsx';
import { fetchClient } from '@/utils/openapi/client.ts';

vi.mock('@/utils/openapi/client.ts');

const mockedToastError = vi.mocked(toast.error);
const mockedToastSuccess = vi.mocked(toast.success);

describe('useAddTenants', () => {
    beforeEach(() => {
        mockedToastError.mockReset();
        mockedToastSuccess.mockReset();
    });

    it('should onboard all tenants and show a success toast', async () => {
        mockServer.use(
            mockHttpHandlers.post('/api/v1/managed-systems/{id}/tenant', () =>
                HttpResponse.json({ id: 'tenant-1' }, { status: 201 }),
            ),
        );

        const { result } = renderHook(() => useAddTenants('sys-1'), { wrapper: Wrapper });

        let ok = false;
        await act(async () => {
            ok = await result.current.addTenants([{ externalId: '123456789012', name: 'Production' }]);
        });

        expect(ok).toBe(true);
        expect(mockedToastSuccess).toHaveBeenCalledWith('managedSystems.detail.tenantsPanel.added');
        expect(mockedToastError).not.toHaveBeenCalled();
    });

    it('should show the server error message on 422 missing tenant config', async () => {
        const message =
            'required env variables are not set on the core: tenant "123456789012": AWS_REGION__123456789012';
        mockServer.use(
            mockHttpHandlers.post('/api/v1/managed-systems/{id}/tenant', () =>
                HttpResponse.json({ message }, { status: 422 }),
            ),
        );

        const { result } = renderHook(() => useAddTenants('sys-1'), { wrapper: Wrapper });

        let ok = true;
        await act(async () => {
            ok = await result.current.addTenants([{ externalId: '123456789012', name: 'Production' }]);
        });

        expect(ok).toBe(false);
        expect(mockedToastError).toHaveBeenCalledWith('managedSystems.detail.tenantsPanel.addError', {
            description: message,
        });
        expect(mockedToastSuccess).not.toHaveBeenCalled();
    });

    it('should show the server error message on 409 conflict', async () => {
        const message = 'tenant external ids collide when normalized for env vars: "a-b" and "a_b"';
        mockServer.use(
            mockHttpHandlers.post('/api/v1/managed-systems/{id}/tenant', () =>
                HttpResponse.json({ message }, { status: 409 }),
            ),
        );

        const { result } = renderHook(() => useAddTenants('sys-1'), { wrapper: Wrapper });

        let ok = true;
        await act(async () => {
            ok = await result.current.addTenants([{ externalId: 'a_b', name: 'Tenant B' }]);
        });

        expect(ok).toBe(false);
        expect(mockedToastError).toHaveBeenCalledWith('managedSystems.detail.tenantsPanel.addError', {
            description: message,
        });
        expect(mockedToastSuccess).not.toHaveBeenCalled();
    });

    it('should surface the error message when fetchClient rejects as production middleware does', async () => {
        const message =
            'required env variables are not set on the core: tenant "123456789012": AWS_REGION__123456789012';
        const postSpy = vi.spyOn(fetchClient, 'POST').mockRejectedValueOnce(new Error(message));

        const { result } = renderHook(() => useAddTenants('sys-1'), { wrapper: Wrapper });

        let ok = true;
        await act(async () => {
            ok = await result.current.addTenants([{ externalId: '123456789012', name: 'Production' }]);
        });

        postSpy.mockRestore();
        expect(ok).toBe(false);
        expect(mockedToastError).toHaveBeenCalledWith('managedSystems.detail.tenantsPanel.addError', {
            description: message,
        });
        expect(mockedToastSuccess).not.toHaveBeenCalled();
    });
});
