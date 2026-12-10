import { Link } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import { cn } from '@/lib/utils';

export type PageTab = { label: string; href: string; title?: string };

/**
 * A page's row of tabs: links under the page header. A row wider than the screen scrolls
 * sideways, fades at the edge that has more tabs, and keeps the current tab in view.
 */
export function PageTabs({
    tabs,
    current,
    label,
    className,
}: {
    tabs: PageTab[];
    current?: string;
    label: string;
    className?: string;
}) {
    const nav = useRef<HTMLElement>(null);
    const [more, setMore] = useState({ start: false, end: false });

    useEffect(() => {
        const element = nav.current;
        if (!element) return;
        const measure = () =>
            setMore({
                start: element.scrollLeft > 1,
                end: element.scrollLeft + element.clientWidth < element.scrollWidth - 1,
            });
        const active = element.querySelector<HTMLElement>('[aria-current="page"]');
        if (active && active.offsetLeft + active.offsetWidth > element.clientWidth) {
            element.scrollLeft = active.offsetLeft - element.clientWidth / 3;
        }
        measure();
        element.addEventListener('scroll', measure, { passive: true });
        const observer = new ResizeObserver(measure);
        observer.observe(element);

        return () => {
            element.removeEventListener('scroll', measure);
            observer.disconnect();
        };
    }, [tabs.length, current]);

    return (
        <div className={cn('relative -mx-4 mb-6 border-b border-border md:mx-0', className)}>
            <nav
                ref={nav}
                aria-label={label}
                className="flex overflow-x-auto px-2 sm:gap-1 sm:px-4 [scrollbar-width:none] md:px-0 [&::-webkit-scrollbar]:hidden"
            >
                {tabs.map((tab) => (
                    <Link
                        key={tab.href}
                        href={tab.href}
                        title={tab.title}
                        aria-current={tab.href === current ? 'page' : undefined}
                        className={cn(
                            '-mb-px shrink-0 border-b-2 px-2 py-2 text-sm whitespace-nowrap sm:px-3',
                            tab.href === current
                                ? 'border-primary font-medium text-foreground'
                                : 'border-transparent text-muted-foreground hover:text-foreground',
                        )}
                    >
                        {tab.label}
                    </Link>
                ))}
            </nav>
            <Fade side="start" show={more.start} />
            <Fade side="end" show={more.end} />
        </div>
    );
}

/** The smaller row under PageTabs, for the pages within the current tab. */
export function SubTabs({ tabs, current, label }: { tabs: PageTab[]; current?: string; label: string }) {
    return (
        <nav aria-label={label} className="-mt-3 mb-6 flex flex-wrap gap-1">
            {tabs.map((tab) => (
                <Link
                    key={tab.href}
                    href={tab.href}
                    aria-current={tab.href === current ? 'page' : undefined}
                    className={cn(
                        'rounded-md px-3 py-1.5 text-sm whitespace-nowrap transition-colors',
                        tab.href === current
                            ? 'bg-muted font-medium text-foreground'
                            : 'text-muted-foreground hover:bg-muted/60 hover:text-foreground',
                    )}
                >
                    {tab.label}
                </Link>
            ))}
        </nav>
    );
}

function Fade({ side, show }: { side: 'start' | 'end'; show: boolean }) {
    return (
        <div
            aria-hidden
            className={cn(
                'pointer-events-none absolute inset-y-0 w-10 from-background transition-opacity',
                side === 'start' ? 'left-0 bg-gradient-to-r' : 'right-0 bg-gradient-to-l',
                show ? 'opacity-100' : 'opacity-0',
            )}
        />
    );
}
