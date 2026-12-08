import { router } from '@inertiajs/react';
import { useSyncExternalStore } from 'react';

import type { TourProgress, TourStep } from '@/types';

/**
 * The welcome tour's state, kept outside React because every page mounts its own layout and the
 * tour carries on across pages. Progress is saved on the server (handlers/tour) so the tour opens
 * once per person. A public demo shares its accounts between visitors, so there progress stays in
 * this browser instead, and every new visitor gets the tour.
 */

export interface TourState {
    /** Whether the card shows. */
    open: boolean;
    steps: TourStep[];
    index: number;
    loading: boolean;
    /** Shrunk to a small bar, so it covers less of the page. */
    minimized: boolean;
}

interface Owner {
    userId: number;
    perBrowser: boolean;
}

let state: TourState = { open: false, steps: [], index: 0, loading: false, minimized: false };
let owner: Owner | null = null;
/** The step a closed tour stopped at, from the server or this browser. */
let savedStep = '';
const listeners = new Set<() => void>();

function set(next: Partial<TourState>) {
    state = { ...state, ...next };
    listeners.forEach((listener) => listener());
}

export function useTour(): TourState {
    return useSyncExternalStore(
        (listener) => {
            listeners.add(listener);
            return () => listeners.delete(listener);
        },
        () => state,
        () => state,
    );
}

const storageKey = (userId: number) => `tradehall:tour:${userId}`;

function readBrowser(userId: number): TourProgress {
    try {
        const saved = JSON.parse(window.localStorage.getItem(storageKey(userId)) ?? 'null');
        if (saved && typeof saved.status === 'string') return { status: saved.status, step: String(saved.step ?? '') };
    } catch {
        // A blocked or corrupt store counts as never having seen the tour.
    }

    return { status: '', step: '' };
}

function save(progress: TourProgress) {
    if (!owner) return;
    savedStep = progress.step;
    if (owner.perBrowser) {
        try {
            window.localStorage.setItem(storageKey(owner.userId), JSON.stringify(progress));
        } catch {
            // Private browsing can refuse storage; the tour still works for this visit.
        }
        return;
    }

    void fetch('/tour', {
        method: 'PUT',
        headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
        body: JSON.stringify(progress),
    }).catch(() => undefined);
}

async function loadSteps(): Promise<TourStep[]> {
    if (state.steps.length > 0) return state.steps;
    set({ loading: true });
    try {
        const response = await fetch('/tour', { headers: { Accept: 'application/json' } });
        const body = response.ok ? await response.json() : { steps: [] };
        const steps = (body.steps ?? []) as TourStep[];
        set({ steps, loading: false });
        return steps;
    } catch {
        set({ loading: false });
        return [];
    }
}

/**
 * Called by the layout on every page. The first time for a user it reads their progress, and
 * opens the tour if they never saw it or left it running.
 */
export function startTourFor(userId: number, serverProgress: TourProgress | null, perBrowser: boolean) {
    if (owner?.userId === userId && owner.perBrowser === perBrowser) return;
    owner = { userId, perBrowser };
    set({ open: false, steps: [], index: 0 });

    const progress = perBrowser ? readBrowser(userId) : (serverProgress ?? { status: '', step: '' });
    savedStep = progress.step;
    if (progress.status === '' || progress.status === 'open') {
        void openTour({ resume: progress.status === 'open', visit: false });
    }
}

/** Opens the tour: at the step it stopped at when resuming, otherwise from the start. */
export async function openTour({ resume = true, visit = true }: { resume?: boolean; visit?: boolean } = {}) {
    const steps = await loadSteps();
    if (steps.length === 0) return;

    const stoppedAt = steps.findIndex((step) => step.key === savedStep);
    const index = resume && stoppedAt >= 0 && stoppedAt < steps.length - 1 ? stoppedAt : 0;
    set({ open: true, index, minimized: false });
    save({ status: 'open', step: steps[index].key });
    if (visit) visitStep(steps[index]);
}

export function goToStep(index: number) {
    const step = state.steps[index];
    if (!step) return;
    set({ index });
    save({ status: 'open', step: step.key });
    visitStep(step);
}

/** Closes the tour where it is, so it can pick up there later. */
export function dismissTour() {
    const step = state.steps[state.index];
    set({ open: false });
    save({ status: 'dismissed', step: step?.key ?? '' });
}

export function finishTour() {
    set({ open: false, index: 0 });
    save({ status: 'done', step: '' });
}

/** Whether a closed tour would pick up partway through, for the button's label. */
export function tourIsPaused(): boolean {
    return savedStep !== '' && savedStep !== 'welcome' && savedStep !== 'done' && !state.open;
}

export function visitStep(step: TourStep) {
    if (step.href && window.location.pathname !== step.href) router.visit(step.href);
}

/** Shrinks the card to a small bar, or opens it again. Lasts until the tour closes. */
export function minimizeTour(minimized: boolean) {
    set({ minimized });
}
