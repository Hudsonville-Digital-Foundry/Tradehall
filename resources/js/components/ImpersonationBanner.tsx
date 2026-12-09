import { router, useForm, usePage } from '@inertiajs/react';
import { Eye, PenLine } from 'lucide-react';
import { useEffect, useState } from 'react';

import { Button, Dialog, Field, Textarea } from '@/components/ui';
import type { SharedProps } from '@/types';

function minutesLeft(at: string, now: number): number {
    return Math.max(0, Math.ceil((new Date(at).getTime() - now) / 60000));
}

/** Tells staff, on every page, that they're viewing the portal as a contact, and takes them back. */
export default function ImpersonationBanner() {
    const { impersonation } = usePage<SharedProps>().props;
    const [now, setNow] = useState(() => Date.now());
    const [switching, setSwitching] = useState(false);
    const form = useForm({ reason: '' });

    useEffect(() => {
        if (!impersonation) return;
        const timer = window.setInterval(() => setNow(Date.now()), 30000);

        return () => window.clearInterval(timer);
    }, [impersonation]);

    if (!impersonation) return null;

    const acting = impersonation.mode === 'act';
    const Icon = acting ? PenLine : Eye;

    return (
        <div
            role="status"
            className={`relative z-50 flex flex-wrap items-center gap-x-3 gap-y-2 border-b px-4 py-2 pt-[max(0.5rem,env(safe-area-inset-top))] text-sm ${acting ? 'border-warning/40 bg-warning text-warning-foreground' : 'border-info/40 bg-info text-info-foreground'}`}
        >
            <Icon className="size-4 shrink-0" aria-hidden />
            <p className="min-w-0 flex-1">
                <span className="font-medium">
                    {acting ? 'Acting as' : 'Viewing as'} {impersonation.contact_name}
                </span>{' '}
                ({impersonation.client_name}). {acting ? 'What you change is logged.' : 'Read-only.'}{' '}
                {minutesLeft(impersonation.ends_at, now)} min left.
            </p>
            <div className="flex gap-2">
                {!acting && impersonation.can_act && (
                    <Button size="sm" variant="outline" onClick={() => setSwitching(true)}>
                        Act as them
                    </Button>
                )}
                <Button size="sm" variant="secondary" onClick={() => router.delete('/impersonation')}>
                    Return to your account
                </Button>
            </div>
            <Dialog
                open={switching}
                onClose={() => setSwitching(false)}
                title={`Act as ${impersonation.contact_name}`}
                description="You'll be able to reply and submit as them. Paying, signing, accepting or declining, and their own settings stay off. Each change is logged."
                footer={
                    <>
                        <Button variant="ghost" onClick={() => setSwitching(false)}>
                            Cancel
                        </Button>
                        <Button
                            disabled={form.processing}
                            onClick={() =>
                                form.put('/impersonation', {
                                    preserveScroll: true,
                                    onSuccess: () => setSwitching(false),
                                })
                            }
                        >
                            Act as them
                        </Button>
                    </>
                }
            >
                <Field
                    label="Why"
                    error={form.errors.reason}
                    hint="Such as: they asked us to open this ticket for them."
                >
                    <Textarea
                        rows={2}
                        value={form.data.reason}
                        onChange={(event) => form.setData('reason', event.target.value)}
                        data-autofocus
                    />
                </Field>
            </Dialog>
        </div>
    );
}
