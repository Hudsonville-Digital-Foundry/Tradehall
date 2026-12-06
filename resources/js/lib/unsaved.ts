import { router } from '@inertiajs/react';
import { useCallback, useEffect, useRef } from 'react';

const MESSAGE = 'You have unsaved changes. Leave this page without saving them?';

/**
 * Asks before leaving a page with unsaved changes, whether by a link, the back button, or closing
 * the tab. Call the returned function just before a save or reset that leaves the page itself.
 */
export function useUnsavedChanges(dirty: boolean, message = MESSAGE): () => void {
    const leaving = useRef(false);

    useEffect(() => {
        leaving.current = false;
        if (!dirty) return;

        const onBeforeUnload = (event: BeforeUnloadEvent) => {
            if (leaving.current) return;
            event.preventDefault();
            event.returnValue = '';
        };
        window.addEventListener('beforeunload', onBeforeUnload);
        const off = router.on('before', (event) => {
            const { visit } = event.detail;
            if (leaving.current || visit.method !== 'get' || visit.prefetch) return;
            if (!window.confirm(message)) {
                event.preventDefault();

                return false;
            }
            leaving.current = true;
        });

        return () => {
            window.removeEventListener('beforeunload', onBeforeUnload);
            off();
        };
    }, [dirty, message]);

    return useCallback(() => {
        leaving.current = true;
    }, []);
}
