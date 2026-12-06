import { useEffect, useState } from 'react';

export type Appearance = 'light' | 'dark' | 'system';

/** The visitor's light or dark choice, kept in this browser. app.html applies it before paint. */
export function useAppearance() {
    const [appearance, setAppearance] = useState<Appearance>(() => stored() ?? installationDefault());

    useEffect(() => {
        apply(appearance);

        if (appearance !== 'system') return;

        const query = window.matchMedia('(prefers-color-scheme: dark)');
        const follow = () => apply('system');
        query.addEventListener('change', follow);

        return () => query.removeEventListener('change', follow);
    }, [appearance]);

    const choose = (next: Appearance) => {
        try {
            localStorage.setItem('appearance', next);
        } catch {
            // Private browsing can refuse storage; the choice still holds for this page.
        }
        setAppearance(next);
    };

    useEffect(() => {
        const onSwitch = (event: Event) => choose((event as CustomEvent<Appearance>).detail);
        window.addEventListener('tradehall:appearance', onSwitch);

        return () => window.removeEventListener('tradehall:appearance', onSwitch);
    });

    return [appearance, choose] as const;
}

/** Switches between light and dark from anywhere, such as a keyboard shortcut. */
export function toggleAppearance() {
    const next: Appearance = document.documentElement.classList.contains('dark') ? 'light' : 'dark';
    try {
        localStorage.setItem('appearance', next);
    } catch {
        // The class below still switches this page.
    }
    apply(next);
    window.dispatchEvent(new CustomEvent<Appearance>('tradehall:appearance', { detail: next }));
}

function stored(): Appearance | null {
    if (typeof window === 'undefined') return null;

    try {
        const value = localStorage.getItem('appearance');

        return value === 'light' || value === 'dark' || value === 'system' ? value : null;
    } catch {
        return null;
    }
}

function installationDefault(): Appearance {
    const value = typeof document === 'undefined' ? null : document.documentElement.dataset.appearance;

    return value === 'light' || value === 'dark' ? value : 'system';
}

function apply(appearance: Appearance) {
    const dark =
        appearance === 'dark' || (appearance === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches);
    document.documentElement.classList.toggle('dark', dark);
}
