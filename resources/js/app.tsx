import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';
import type { ComponentType } from 'react';
import { startErrorTracking } from './lib/error-tracking';
import { sseLive } from './lib/live';

type PageModule = { default: ComponentType };

// Core pages live in resources/js/pages; each module ships its own under modules/<id>/resources/js/pages...
const pages = import.meta.glob<PageModule>(['./pages/**/*.tsx', '../../modules/*/resources/js/pages/**/*.tsx']);

function resolve(name: string) {
    const page =
        pages[`./pages/${name}.tsx`] ??
        Object.entries(pages).find(([path]) => path.endsWith(`/resources/js/pages/${name}.tsx`))?.[1];

    if (!page) {
        throw new Error(`Page not found: ${name}`);
    }

    return page().then((module) => module.default);
}

// The business's name, which app.html writes on every full page load, ends each page title.
const appName =
    typeof document === 'undefined'
        ? ''
        : (document.querySelector<HTMLMetaElement>('meta[name="application-name"]')?.content ?? '');

startErrorTracking();

void createInertiaApp({
    serverHead: true,
    resolve,
    title: (title) => (title && appName && title !== appName ? `${title} · ${appName}` : title || appName),
    progress: {
        color: 'var(--primary)',
    },
    live: { transport: sseLive() },
});

if (import.meta.env.DEV && typeof document !== 'undefined') {
    document.addEventListener('laravel:restarted', (event) => {
        event.preventDefault();
        router.reload();
    });
}
