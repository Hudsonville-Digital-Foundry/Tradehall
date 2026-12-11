import { useEffect } from 'react';

let locks = 0;

/**
 * Stops the page behind a menu or modal from scrolling while it's open. iOS Safari only honours
 * overflow: hidden on the root element, and a scroll that reaches the page there also slides the
 * browser's toolbar, which resizes the viewport under every fixed element. Counted, so a dialog
 * opened from the phone menu doesn't unlock the page when it closes.
 */
export function useScrollLock(active: boolean) {
    useEffect(() => {
        if (!active) return;

        const root = document.documentElement;
        if (locks++ === 0) {
            root.style.overflow = 'hidden';
            document.body.style.overflow = 'hidden';
        }

        return () => {
            if (--locks === 0) {
                root.style.overflow = '';
                document.body.style.overflow = '';
            }
        };
    }, [active]);
}
