import { Link, router } from '@inertiajs/react';
import { Fragment, useEffect, useMemo, useRef, useState } from 'react';

import { Dialog, Kbd } from '@/components/ui';
import { toggleAppearance } from '@/lib/appearance';
import { openTour } from '@/lib/tour';
import {
    bindingKeys,
    hasCommandModifier,
    isTyping,
    resolveBindings,
    ShortcutMatcher,
    shortcutActions,
    stepFromEvent,
    type ShortcutAction,
} from '@/lib/shortcuts';
import type { NavItem, QuickAction, ShortcutSettings } from '@/types';

/**
 * Listens for the user's keyboard shortcuts on every page and runs them. Returns each action's
 * binding, so the command palette can show them.
 */
export function useKeyboardShortcuts({
    navigation,
    quickActions,
    settings,
    isStaff,
    openPalette,
    openHelp,
}: {
    navigation: NavItem[];
    quickActions: QuickAction[];
    settings: ShortcutSettings | null;
    isStaff: boolean;
    openPalette: () => void;
    openHelp: () => void;
}) {
    const actions = useMemo(
        () => shortcutActions(navigation, quickActions, isStaff),
        [navigation, quickActions, isStaff],
    );
    const bindings = useMemo(() => resolveBindings(actions, settings), [actions, settings]);
    const [waitingFor, setWaitingFor] = useState<string | null>(null);

    // The latest handlers, so the listener below is added once.
    const run = useRef<(id: string) => void>(() => undefined);
    run.current = (id: string) => {
        if (id === 'palette') return openPalette();
        if (id === 'help') return openHelp();
        if (id === 'appearance') return toggleAppearance();
        if (id === 'tour') return void openTour();
        if (id === 'search') {
            const field = document.querySelector<HTMLInputElement>(
                'main [data-page-search], main input[type="search"]',
            );
            if (field) {
                field.focus();
                field.select();
            } else {
                openPalette();
            }
            return;
        }
        if (id === 'submit') {
            const form = (document.activeElement as HTMLElement | null)?.closest('form');
            form?.requestSubmit();
            return;
        }
        if (id.startsWith('go:')) return router.visit(id.slice(3));
        if (id.startsWith('new:')) {
            const action = quickActions.find((candidate) => `new:${candidate.key}` === id);
            if (action) router.visit(action.href);
        }
    };

    useEffect(() => {
        const matcher = new ShortcutMatcher(bindings);
        const commandOnly = settings?.disabled ?? false;

        const onKey = (event: KeyboardEvent) => {
            if (event.defaultPrevented || event.isComposing || event.repeat) return;
            // A dialog or menu that's open handles its own keys, except the palette's own toggle.
            const inDialog = (event.target as HTMLElement | null)?.closest?.('[role="dialog"]');

            const step = stepFromEvent(event);
            if (!step) return;
            const command = hasCommandModifier(step);
            if ((isTyping(event.target) || inDialog || commandOnly) && !command) {
                matcher.reset();
                setWaitingFor(null);
                return;
            }

            const { action, waiting } = matcher.match(step);
            setWaitingFor(waiting ? step : null);
            if (!action) return;

            const definition = actions.find((candidate) => candidate.id === action);
            if (inDialog && action !== 'palette') return;
            if (isTyping(event.target) && !definition?.inFields) return;

            event.preventDefault();
            run.current(action);
        };

        window.addEventListener('keydown', onKey);

        return () => {
            window.removeEventListener('keydown', onKey);
            matcher.reset();
        };
    }, [actions, bindings, settings?.disabled]);

    useEffect(() => {
        if (!waitingFor) return;
        const timer = window.setTimeout(() => setWaitingFor(null), 1000);

        return () => window.clearTimeout(timer);
    }, [waitingFor]);

    return { actions, bindings, waitingFor };
}

/** A binding drawn as keys, such as ⌘ K or G then C. */
export function ShortcutKeys({ binding, className }: { binding: string; className?: string }) {
    const [steps, setSteps] = useState<string[][]>(() => bindingKeys(binding, false));
    useEffect(() => setSteps(bindingKeys(binding)), [binding]);

    if (steps.length === 0) return <span className="text-xs text-muted-foreground">Off</span>;

    return (
        <span className={className}>
            {steps.map((keys, index) => (
                <Fragment key={index}>
                    {index > 0 && <span className="mx-1 text-[11px] text-muted-foreground">then</span>}
                    <span className="inline-flex gap-0.5">
                        {keys.map((key) => (
                            <Kbd key={key}>{key}</Kbd>
                        ))}
                    </span>
                </Fragment>
            ))}
        </span>
    );
}

/** The ? overlay: every shortcut the user has, grouped, with a way to change them. */
export function ShortcutHelp({
    open,
    onClose,
    actions,
    bindings,
    disabled,
}: {
    open: boolean;
    onClose: () => void;
    actions: ShortcutAction[];
    bindings: Map<string, string>;
    disabled: boolean;
}) {
    const groups = (['General', 'Go to', 'Create'] as const)
        .map((group) => ({
            group,
            actions: actions.filter((action) => action.group === group && bindings.get(action.id)),
        }))
        .filter((group) => group.actions.length > 0);

    return (
        <Dialog
            open={open}
            onClose={onClose}
            title="Keyboard shortcuts"
            className="sm:max-w-2xl"
            description={
                disabled
                    ? 'Single-key shortcuts are off. Shortcuts with Ctrl or ⌘ still work.'
                    : 'Press the keys shown. For two steps, press the first, let go, then the second.'
            }
            footer={
                <Link
                    href="/settings/shortcuts"
                    onClick={onClose}
                    className="text-sm font-medium text-primary underline-offset-4 hover:underline"
                >
                    Change shortcuts
                </Link>
            }
        >
            <div className="grid gap-x-8 gap-y-5 sm:grid-cols-2">
                {groups.map(({ group, actions }) => (
                    <section key={group} className="min-w-0">
                        <h3 className="mb-2 text-xs font-medium tracking-wide text-muted-foreground uppercase">
                            {group}
                        </h3>
                        <ul className="space-y-1">
                            {actions.map((action) => (
                                <li key={action.id} className="flex items-center justify-between gap-3 py-1 text-sm">
                                    <span className="min-w-0 truncate">{action.label}</span>
                                    <ShortcutKeys binding={bindings.get(action.id) ?? ''} className="shrink-0" />
                                </li>
                            ))}
                        </ul>
                    </section>
                ))}
            </div>
        </Dialog>
    );
}

/** A small hint while a two-step shortcut waits for its second key. */
export function ShortcutPending({ step }: { step: string | null }) {
    if (!step) return null;

    return (
        <div
            aria-hidden
            className="pointer-events-none fixed bottom-6 left-1/2 z-[60] hidden -translate-x-1/2 animate-pop-in items-center gap-2 rounded-full border bg-popover px-3 py-1.5 text-xs text-muted-foreground shadow-lg md:flex"
        >
            <ShortcutKeys binding={step} />
            <span>then…</span>
        </div>
    );
}
