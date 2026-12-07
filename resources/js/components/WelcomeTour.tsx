import { Compass, Lightbulb, X } from 'lucide-react';
import { useEffect, useId, useRef, type KeyboardEvent } from 'react';

import { Button } from '@/components/ui';
import { toast } from '@/lib/toast';
import { dismissTour, finishTour, goToStep, openTour, useTour, visitStep } from '@/lib/tour';
import { cn } from '@/lib/utils';

/**
 * The welcome tour's card. The first step greets the person in the middle of the screen; the rest
 * sit in a corner so the page they describe stays in view and usable. Closing keeps the place, so
 * Take the tour in the sidebar or the command palette picks up there.
 */
export default function WelcomeTour({ path, hasTabBar }: { path: string; hasTabBar: boolean }) {
    const { open, steps, index } = useTour();
    const heading = useRef<HTMLHeadingElement>(null);
    const titleId = useId();
    const step = steps[index];

    // Move focus to each new step, so keyboard and screen reader users follow along.
    useEffect(() => {
        if (open) heading.current?.focus({ preventScroll: true });
    }, [open, index]);

    if (!open || !step) return null;

    const last = index === steps.length - 1;
    const welcome = index === 0;
    const elsewhere = step.href !== undefined && step.href !== '' && step.href !== path;

    const close = () => {
        dismissTour();
        toast('Tour closed. Pick it up any time from Take the tour.', {
            tone: 'info',
            action: { label: 'Undo', onClick: () => void openTour() },
        });
    };
    const next = () => (last ? finishTour() : goToStep(index + 1));

    const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
        if (event.key === 'Escape') {
            event.stopPropagation();
            close();
        }
    };

    if (welcome) {
        return (
            <div className="fixed inset-0 z-50 flex items-end justify-center sm:items-center sm:p-4">
                <button
                    type="button"
                    tabIndex={-1}
                    aria-label="Not now"
                    className="absolute inset-0 animate-fade-in bg-black/40"
                    onClick={close}
                />
                <div
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby={titleId}
                    onKeyDown={onKeyDown}
                    className="relative w-full max-w-md animate-slide-up rounded-t-xl border bg-popover p-6 pb-[calc(1.5rem+env(safe-area-inset-bottom))] text-popover-foreground shadow-2xl sm:animate-pop-in sm:rounded-xl sm:pb-6"
                >
                    <div className="mb-4 flex size-11 items-center justify-center rounded-full bg-primary/10 text-primary">
                        <Compass className="size-6" aria-hidden />
                    </div>
                    <h2 id={titleId} ref={heading} tabIndex={-1} className="text-xl font-semibold outline-none">
                        {step.title}
                    </h2>
                    <p className="mt-2 text-sm text-muted-foreground">{step.body}</p>
                    {step.try && <p className="mt-3 text-sm text-muted-foreground">{step.try}</p>}
                    <div className="mt-6 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
                        <Button variant="ghost" onClick={close}>
                            Not now
                        </Button>
                        <Button onClick={next} autoFocus>
                            {steps.length > 1 ? `Show me around (${steps.length - 1} stops)` : 'Done'}
                        </Button>
                    </div>
                </div>
            </div>
        );
    }

    return (
        <div
            role="dialog"
            aria-modal="false"
            aria-labelledby={titleId}
            onKeyDown={onKeyDown}
            className={cn(
                'fixed inset-x-3 z-40 animate-slide-up rounded-xl border bg-popover text-popover-foreground shadow-2xl md:inset-x-auto md:right-6 md:bottom-6 md:w-96 md:animate-pop-in',
                hasTabBar
                    ? 'bottom-[calc(4.75rem+env(safe-area-inset-bottom))]'
                    : 'bottom-[calc(1rem+env(safe-area-inset-bottom))]',
            )}
        >
            <div className="flex items-center justify-between gap-3 px-5 pt-4">
                <span className="text-xs font-medium text-muted-foreground" aria-live="polite">
                    Step {index} of {steps.length - 1}
                </span>
                <button
                    type="button"
                    onClick={close}
                    className="-mr-2 rounded-md p-1.5 text-muted-foreground hover:bg-accent hover:text-accent-foreground"
                    aria-label="Close the tour"
                    title="Close the tour (you can pick it up later)"
                >
                    <X className="size-4" aria-hidden />
                </button>
            </div>
            <div className="mx-5 mt-2 h-1 overflow-hidden rounded-full bg-muted" aria-hidden>
                <div
                    className="h-full rounded-full bg-primary transition-[width] duration-300"
                    style={{ width: `${(index / (steps.length - 1)) * 100}%` }}
                />
            </div>
            <div className="max-h-[45vh] overflow-y-auto px-5 pt-3 md:max-h-none">
                <h2 id={titleId} ref={heading} tabIndex={-1} className="text-base font-semibold outline-none">
                    {step.title}
                </h2>
                <p className="mt-1.5 text-sm text-muted-foreground">{step.body}</p>
                {step.try && !elsewhere && (
                    <p className="mt-3 flex gap-2 rounded-md bg-muted px-3 py-2 text-sm">
                        <Lightbulb className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden />
                        <span>{step.try}</span>
                    </p>
                )}
                {elsewhere && (
                    <button
                        type="button"
                        onClick={() => visitStep(step)}
                        className="mt-3 text-sm font-medium text-primary underline-offset-4 hover:underline"
                    >
                        Open {step.title}
                    </button>
                )}
            </div>
            <div className="flex items-center justify-between gap-2 px-5 pt-4 pb-4">
                {last ? (
                    <span />
                ) : (
                    <Button variant="ghost" size="sm" onClick={close} className="-ml-2 text-muted-foreground">
                        Skip for now
                    </Button>
                )}
                <div className="flex gap-2">
                    <Button variant="outline" size="sm" onClick={() => goToStep(index - 1)} disabled={index <= 1}>
                        Back
                    </Button>
                    <Button size="sm" onClick={next}>
                        {last ? 'Finish' : 'Next'}
                    </Button>
                </div>
            </div>
        </div>
    );
}
