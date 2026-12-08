import { router, usePage } from '@inertiajs/react';
import { RotateCcw } from 'lucide-react';
import { useEffect, useMemo, useRef, useState } from 'react';

import { ShortcutKeys } from '@/components/KeyboardShortcuts';
import { Button, Checkbox, Kbd, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import {
    changedBindings,
    hasCommandModifier,
    isBindable,
    resolveBindings,
    shortcutActions,
    stepFromEvent,
    type ShortcutAction,
} from '@/lib/shortcuts';
import { useUnsavedChanges } from '@/lib/unsaved';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

/** How long after the first key a second one still counts as part of the same shortcut. */
const SEQUENCE_WAIT = 900;

/** Whether two bindings collide: the same keys, or one is the first step of the other. */
function collides(a: string, b: string): boolean {
    if (!a || !b) return false;

    return a === b || a.split(' ')[0] === b || b.split(' ')[0] === a;
}

export default function Shortcuts() {
    const page = usePage<SharedProps>();
    const { navigation, quick_actions: quickActions, auth } = page.props;
    const saved = page.props.shortcuts;
    const actions = useMemo(
        () => shortcutActions(navigation, quickActions, auth.user?.is_staff ?? false),
        [navigation, quickActions, auth.user?.is_staff],
    );
    const savedBindings = useMemo(() => resolveBindings(actions, saved), [actions, saved]);

    const [bindings, setBindings] = useState(savedBindings);
    const [disabled, setDisabled] = useState(saved?.disabled ?? false);
    const [recording, setRecording] = useState<string | null>(null);
    const [notice, setNotice] = useState<{ id: string; text: string } | null>(null);
    const [saving, setSaving] = useState(false);

    useEffect(() => setBindings(savedBindings), [savedBindings]);
    useEffect(() => setDisabled(saved?.disabled ?? false), [saved?.disabled]);

    const dirty =
        disabled !== (saved?.disabled ?? false) ||
        actions.some((action) => bindings.get(action.id) !== savedBindings.get(action.id));
    const leave = useUnsavedChanges(dirty);

    const assign = (id: string, binding: string) => {
        const next = new Map(bindings);
        const bumped = binding
            ? actions.filter((action) => action.id !== id && collides(next.get(action.id) ?? '', binding))
            : [];
        for (const action of bumped) next.set(action.id, '');
        next.set(id, binding);
        setBindings(next);
        setNotice(
            bumped.length > 0
                ? {
                      id,
                      text: `Turned off ${bumped.map((action) => action.label).join(', ')}, which used the same keys.`,
                  }
                : null,
        );
    };

    const save = () => {
        const changed = changedBindings(actions, bindings);
        setSaving(true);
        leave();
        router.put(
            '/settings/shortcuts',
            { bindings: changed, disabled },
            { preserveScroll: true, onFinish: () => setSaving(false) },
        );
    };

    const groups = (['General', 'Go to', 'Create'] as const)
        .map((group) => ({ group, actions: actions.filter((action) => action.group === group) }))
        .filter((group) => group.actions.length > 0);

    return (
        <SettingsLayout
            title="Keyboard shortcuts"
            description={
                <>
                    Press <Kbd>?</Kbd> on any page to see these. Changes follow you to every device you sign in on.
                </>
            }
        >
            <div className="space-y-6 pb-24 md:pb-0">
                <Panel>
                    <label className="flex items-start gap-3 text-sm">
                        <Checkbox
                            checked={!disabled}
                            onChange={(event) => setDisabled(!event.target.checked)}
                            className="mt-0.5"
                        />
                        <span>
                            <span className="font-medium">Single-key shortcuts</span>
                            <span className="block text-muted-foreground">
                                Shortcuts like <Kbd>?</Kbd> or <Kbd>G</Kbd> <Kbd>C</Kbd> that don’t use Ctrl or ⌘. Turn
                                them off if they get in the way of a screen reader or voice control. They never fire
                                while you type in a field.
                            </span>
                        </span>
                    </label>
                </Panel>

                {groups.map(({ group, actions: grouped }) => (
                    <Panel key={group} title={group}>
                        <ul className="-my-2 divide-y">
                            {grouped.map((action) => (
                                <ShortcutRow
                                    key={action.id}
                                    action={action}
                                    binding={bindings.get(action.id) ?? ''}
                                    recording={recording === action.id}
                                    muted={disabled && !hasCommandModifier(bindings.get(action.id) ?? '')}
                                    notice={notice?.id === action.id ? notice.text : null}
                                    onRecord={() => {
                                        setNotice(null);
                                        setRecording(action.id);
                                    }}
                                    onRecorded={(binding) => {
                                        setRecording(null);
                                        if (binding !== null) assign(action.id, binding);
                                    }}
                                    onReset={() => assign(action.id, action.defaultBinding)}
                                />
                            ))}
                        </ul>
                    </Panel>
                ))}
            </div>

            <div className="fixed inset-x-0 bottom-0 z-20 flex flex-wrap items-center justify-end gap-2 border-t bg-background/95 px-4 py-3 backdrop-blur md:static md:mt-6 md:justify-start md:border-0 md:bg-transparent md:p-0 md:backdrop-blur-none">
                {dirty && (
                    <span className="mr-auto flex animate-fade-in items-center gap-1.5 text-xs text-muted-foreground md:order-last md:mr-0 md:ml-2">
                        <span className="size-1.5 rounded-full bg-warning" aria-hidden />
                        Unsaved changes
                    </span>
                )}
                <Button
                    variant="ghost"
                    onClick={() => {
                        if (window.confirm('Put every shortcut back to its default?')) {
                            leave();
                            router.delete('/settings/shortcuts', { preserveScroll: true });
                        }
                    }}
                >
                    Reset all
                </Button>
                <Button onClick={save} disabled={saving || !dirty}>
                    {saving ? 'Saving…' : 'Save shortcuts'}
                </Button>
            </div>
        </SettingsLayout>
    );
}

function ShortcutRow({
    action,
    binding,
    recording,
    muted,
    notice,
    onRecord,
    onRecorded,
    onReset,
}: {
    action: ShortcutAction;
    binding: string;
    recording: boolean;
    muted: boolean;
    notice: string | null;
    onRecord: () => void;
    /** The new binding, "" to turn it off, or null when recording was cancelled. */
    onRecorded: (binding: string | null) => void;
    onReset: () => void;
}) {
    const [steps, setSteps] = useState<string[]>([]);
    const timer = useRef<number | undefined>(undefined);
    const recorded = useRef(onRecorded);
    recorded.current = onRecorded;

    useEffect(() => {
        if (!recording) return;
        setSteps([]);
        let captured: string[] = [];

        const finish = (result: string | null) => {
            window.clearTimeout(timer.current);
            window.removeEventListener('keydown', onKey, true);
            recorded.current(result);
        };
        const onKey = (event: KeyboardEvent) => {
            event.preventDefault();
            event.stopPropagation();
            if (event.key === 'Escape' && captured.length === 0) return finish(null);
            if ((event.key === 'Backspace' || event.key === 'Delete') && captured.length === 0) return finish('');

            const step = stepFromEvent(event);
            if (!step || !isBindable(step)) return;
            captured = [...captured, step];
            setSteps(captured);
            window.clearTimeout(timer.current);
            // A step with a modifier is complete on its own; a plain key may start a sequence.
            if (captured.length === 2 || hasCommandModifier(step)) return finish(captured.join(' '));
            timer.current = window.setTimeout(() => finish(captured.join(' ')), SEQUENCE_WAIT);
        };
        window.addEventListener('keydown', onKey, true);

        return () => {
            window.clearTimeout(timer.current);
            window.removeEventListener('keydown', onKey, true);
        };
    }, [recording]);

    const changed = binding !== action.defaultBinding;

    return (
        <li className="py-2.5">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
                <span className="min-w-0 flex-1 text-sm">
                    {action.label}
                    {changed && <span className="ml-2 text-xs text-muted-foreground">Changed</span>}
                </span>
                {recording ? (
                    <span
                        role="status"
                        className="flex min-h-8 animate-fade-in items-center gap-2 rounded-md border border-primary/50 bg-primary/5 px-2.5 text-xs text-primary"
                    >
                        {steps.length > 0 ? <ShortcutKeys binding={steps.join(' ')} /> : 'Press keys…'}
                        <span className="text-muted-foreground">Esc cancels, ⌫ turns off</span>
                    </span>
                ) : (
                    <button
                        type="button"
                        onClick={onRecord}
                        title="Change this shortcut"
                        className={cn(
                            'flex min-h-8 items-center rounded-md border border-transparent px-2 transition-colors hover:border-input hover:bg-accent',
                            muted && 'opacity-50',
                        )}
                    >
                        <ShortcutKeys binding={binding} />
                        <span className="sr-only">, change the shortcut for {action.label}</span>
                    </button>
                )}
                <Button
                    variant="ghost"
                    size="icon"
                    onClick={onReset}
                    disabled={!changed || recording}
                    title={action.defaultBinding ? 'Back to the default' : 'Turn off'}
                    aria-label={`Reset the shortcut for ${action.label}`}
                    className={cn(!changed && 'invisible')}
                >
                    <RotateCcw className="size-3.5" aria-hidden />
                </Button>
            </div>
            {notice && <p className="mt-1.5 animate-fade-in text-xs text-warning">{notice}</p>}
        </li>
    );
}
