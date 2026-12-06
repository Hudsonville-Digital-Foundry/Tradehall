import { X } from 'lucide-react';
import { useEffect, useId, useRef, type ReactNode } from 'react';
import { createPortal } from 'react-dom';

import { cn } from '@/lib/utils';

/**
 * A modal over the page. Escape or a click outside closes it, focus moves into it when it opens
 * and back to where it was when it closes.
 */
export function Dialog({
    open,
    onClose,
    title,
    description,
    footer,
    className,
    children,
}: {
    open: boolean;
    onClose: () => void;
    title: string;
    description?: ReactNode;
    footer?: ReactNode;
    className?: string;
    children: ReactNode;
}) {
    const panel = useRef<HTMLDivElement>(null);
    const titleId = useId();

    useEffect(() => {
        if (!open) return;

        const previous = document.activeElement as HTMLElement | null;
        requestAnimationFrame(() => {
            const target =
                panel.current?.querySelector<HTMLElement>('[autofocus], [data-autofocus]') ??
                panel.current?.querySelector<HTMLElement>('textarea, input, button:not([data-dialog-close])');
            (target ?? panel.current)?.focus();
        });
        const onKey = (event: KeyboardEvent) => {
            if (event.key === 'Escape') {
                event.stopPropagation();
                onClose();
            }
        };
        window.addEventListener('keydown', onKey, true);
        const overflow = document.body.style.overflow;
        document.body.style.overflow = 'hidden';

        return () => {
            window.removeEventListener('keydown', onKey, true);
            document.body.style.overflow = overflow;
            previous?.focus?.();
        };
    }, [open, onClose]);

    if (!open || typeof document === 'undefined') return null;

    return createPortal(
        <div className="fixed inset-0 z-50 flex items-end justify-center sm:items-center sm:p-4">
            <button
                type="button"
                tabIndex={-1}
                aria-label="Close"
                className="absolute inset-0 animate-fade-in bg-black/50"
                onClick={onClose}
            />
            <div
                ref={panel}
                role="dialog"
                aria-modal="true"
                aria-labelledby={titleId}
                tabIndex={-1}
                className={cn(
                    'relative flex max-h-[92vh] w-full max-w-lg animate-slide-up flex-col overflow-hidden rounded-t-xl border bg-popover text-popover-foreground shadow-2xl outline-none sm:animate-pop-in sm:rounded-xl',
                    className,
                )}
            >
                <header className="flex items-start justify-between gap-3 border-b px-5 py-4">
                    <div className="min-w-0">
                        <h2 id={titleId} className="text-base font-semibold">
                            {title}
                        </h2>
                        {description && <div className="mt-0.5 text-sm text-muted-foreground">{description}</div>}
                    </div>
                    <button
                        type="button"
                        data-dialog-close
                        onClick={onClose}
                        aria-label="Close"
                        className="-mt-1 -mr-2 rounded-md p-2 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                    >
                        <X className="size-4" aria-hidden />
                    </button>
                </header>
                <div className="overflow-y-auto px-5 py-4">{children}</div>
                {footer && (
                    <footer className="flex flex-wrap items-center justify-end gap-2 border-t px-5 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
                        {footer}
                    </footer>
                )}
            </div>
        </div>,
        document.body,
    );
}
