import { useEffect, useState } from 'react';

import { cn } from '@/lib/utils';
import type { Brand } from '@/types';

/**
 * The business's logo on the page's own background: the dark mode logo in dark mode, when there
 * is one. Print always uses the light one, since paper is white.
 */
export default function BrandLogo({ brand, className }: { brand: Brand; className?: string }) {
    const light = brand.logo_url ?? brand.logo_dark_url;
    const dark = brand.logo_dark_url ?? brand.logo_url;
    if (!light || !dark) return null;

    if (light === dark) {
        return <img src={light} alt={brand.name} className={cn('object-contain', className)} />;
    }

    return (
        <>
            <img src={light} alt={brand.name} className={cn('object-contain dark:hidden print:block', className)} />
            <img
                src={dark}
                alt={brand.name}
                className={cn('hidden object-contain dark:block print:hidden', className)}
            />
        </>
    );
}

/**
 * The logo that suits the sidebar, which has its own colour and is dark in both modes unless a
 * theme says otherwise. A light-only logo on a dark sidebar keeps a white backing so it stays
 * visible. A wide logo carries the business name itself, so `wide` lets the caller hide the name.
 */
export function SidebarLogo({ brand, onWide }: { brand: Brand; onWide: (wide: boolean) => void }) {
    const darkSidebar = useDarkColor('--sidebar');
    const src = darkSidebar ? (brand.logo_dark_url ?? brand.logo_url) : (brand.logo_url ?? brand.logo_dark_url);
    const backed = darkSidebar && !brand.logo_dark_url;

    useEffect(() => {
        if (!src) onWide(false);
    }, [src, onWide]);

    if (!src) return null;

    return (
        <img
            key={src}
            src={src}
            alt=""
            onLoad={(event) => onWide(event.currentTarget.naturalWidth >= 2 * event.currentTarget.naturalHeight)}
            className={cn('h-8 w-auto max-w-44 shrink-0 object-contain', backed && 'rounded bg-white p-0.5')}
        />
    );
}

/** Whether a CSS colour variable on the page root is dark, rechecked when the mode changes. */
function useDarkColor(variable: string): boolean {
    const [dark, setDark] = useState(true);

    useEffect(() => {
        const root = document.documentElement;
        const check = () => setDark(isDark(getComputedStyle(root).getPropertyValue(variable).trim()));
        check();
        const observer = new MutationObserver(check);
        observer.observe(root, { attributes: true, attributeFilter: ['class', 'style'] });

        return () => observer.disconnect();
    }, [variable]);

    return dark;
}

// The canvas reads any CSS colour syntax a theme might use (hex, rgb, oklch) as plain RGB.
function isDark(color: string): boolean {
    const context = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
    if (!color || !context) return true;
    context.fillStyle = color;
    context.fillRect(0, 0, 1, 1);
    const [r, g, b] = context.getImageData(0, 0, 1, 1).data;

    return 0.2126 * r + 0.7152 * g + 0.0722 * b < 128;
}
