import { usePage } from '@inertiajs/react';
import { CircleAlert, CircleCheck, Info, X } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';

import type { ToastMessage } from '@/lib/toast';
import { cn } from '@/lib/utils';

interface Shown extends ToastMessage {
    id: number;
    leaving: boolean;
}

const LIFETIME = 4500;

const icons = { success: CircleCheck, info: Info, error: CircleAlert };
const tones = {
    success: 'text-success',
    info: 'text-info',
    error: 'text-destructive',
};

/** The stack of toasts: the flash message a visit brings back, and any page's toast() calls. */
export default function Toaster() {
    const page = usePage();
    const [toasts, setToasts] = useState<Shown[]>([]);
    const nextId = useRef(1);
    const timers = useRef(new Map<number, number>());

    const dismiss = useCallback((id: number) => {
        window.clearTimeout(timers.current.get(id));
        timers.current.delete(id);
        setToasts((current) => current.map((toast) => (toast.id === id ? { ...toast, leaving: true } : toast)));
        window.setTimeout(() => setToasts((current) => current.filter((toast) => toast.id !== id)), 160);
    }, []);

    const schedule = useCallback(
        (id: number) =>
            timers.current.set(
                id,
                window.setTimeout(() => dismiss(id), LIFETIME),
            ),
        [dismiss],
    );

    const show = useCallback(
        (toast: ToastMessage) => {
            const id = nextId.current++;
            setToasts((current) => [...current.slice(-2), { ...toast, id, leaving: false }]);
            schedule(id);
        },
        [schedule],
    );

    const flash = page.flash?.toast;
    useEffect(() => {
        if (typeof flash === 'string' && flash !== '') show({ message: flash, tone: 'success' });
    }, [page.flash, flash, show]);

    // A public demo, or staff viewing as a contact, explains what it refused under its own key,
    // whichever form was sent.
    const errors = page.props.errors as Record<string, string> | undefined;
    const refused = errors?.demo ?? errors?.impersonation;
    useEffect(() => {
        if (typeof refused === 'string' && refused !== '') show({ message: refused, tone: 'error' });
    }, [page.props.errors, refused, show]);

    useEffect(() => {
        const onToast = (event: Event) => show((event as CustomEvent<ToastMessage>).detail);
        window.addEventListener('tradehall:toast', onToast);
        const pending = timers.current;

        return () => {
            window.removeEventListener('tradehall:toast', onToast);
            pending.forEach((timer) => window.clearTimeout(timer));
        };
    }, [show]);

    return (
        <div
            role="status"
            aria-live="polite"
            className="pointer-events-none fixed inset-x-0 bottom-[calc(4.5rem+env(safe-area-inset-bottom))] z-[60] flex flex-col items-center gap-2 px-4 md:inset-x-auto md:right-6 md:bottom-6 md:items-end"
        >
            {toasts.map((toast) => {
                const tone = toast.tone ?? 'success';
                const Icon = icons[tone];

                return (
                    <div
                        key={toast.id}
                        onMouseEnter={() => window.clearTimeout(timers.current.get(toast.id))}
                        onMouseLeave={() => schedule(toast.id)}
                        className={cn(
                            'pointer-events-auto flex w-full max-w-sm items-center gap-3 rounded-lg border bg-popover py-2.5 pr-2 pl-3.5 text-sm text-popover-foreground shadow-lg transition-[opacity,transform] duration-150',
                            toast.leaving ? 'translate-y-1 opacity-0' : 'animate-slide-up',
                        )}
                    >
                        <Icon className={cn('size-4 shrink-0', tones[tone])} aria-hidden />
                        <span className="min-w-0 flex-1">{toast.message}</span>
                        {toast.action && (
                            <button
                                type="button"
                                onClick={() => {
                                    toast.action?.onClick();
                                    dismiss(toast.id);
                                }}
                                className="shrink-0 rounded-md px-2 py-1 font-medium text-primary transition-colors hover:bg-accent"
                            >
                                {toast.action.label}
                            </button>
                        )}
                        <button
                            type="button"
                            onClick={() => dismiss(toast.id)}
                            aria-label="Dismiss"
                            className="shrink-0 rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                        >
                            <X className="size-3.5" aria-hidden />
                        </button>
                    </div>
                );
            })}
        </div>
    );
}
