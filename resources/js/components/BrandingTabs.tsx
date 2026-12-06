import { Link, usePage } from '@inertiajs/react';

import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

const tabs = [
    { label: 'Branding', href: '/settings/branding' },
    { label: 'Theme', href: '/settings/branding/theme' },
    { label: 'Custom code', href: '/settings/branding/code' },
];

/** Switches between the three white-labelling pages, showing only those the user may open. */
export default function BrandingTabs() {
    const page = usePage<SharedProps>();
    const allowed = new Set((page.props.settings_sections ?? []).map((section) => section.href));
    const path = page.url.split('?')[0];

    return (
        <nav aria-label="Branding" className="-mx-4 mb-6 flex gap-1 overflow-x-auto border-b px-4 md:mx-0 md:px-0">
            {tabs
                .filter((tab) => allowed.has(tab.href))
                .map((tab) => (
                    <Link
                        key={tab.href}
                        href={tab.href}
                        aria-current={path === tab.href ? 'page' : undefined}
                        className={cn(
                            '-mb-px shrink-0 border-b-2 px-3 py-2 text-sm whitespace-nowrap',
                            path === tab.href
                                ? 'border-primary font-medium text-foreground'
                                : 'border-transparent text-muted-foreground hover:text-foreground',
                        )}
                    >
                        {tab.label}
                    </Link>
                ))}
        </nav>
    );
}
