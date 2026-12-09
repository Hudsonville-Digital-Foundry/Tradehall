import { useForm } from '@inertiajs/react';

import { Button, Dialog, Field, Input, Textarea } from '@/components/ui';
import type { ClientContact } from '@/types';

/** Asks why, and for the staff member's password, before showing the portal as the contact. */
export default function ViewAsDialog({ contact, onClose }: { contact: ClientContact | null; onClose: () => void }) {
    const form = useForm({ reason: '', password: '' });
    const submit = () => {
        if (!contact?.user_id) return;
        form.post(`/settings/users/${contact.user_id}/impersonation`, {
            onSuccess: () => form.reset(),
            onError: () => form.reset('password'),
        });
    };

    return (
        <Dialog
            open={contact !== null}
            onClose={onClose}
            title={contact ? `View the portal as ${contact.name}` : ''}
            description="You'll see exactly what they see, read-only, for up to an hour. Each view is logged with your reason."
            footer={
                <>
                    <Button variant="ghost" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button disabled={form.processing} onClick={submit}>
                        View as {contact?.name}
                    </Button>
                </>
            }
        >
            <form
                className="grid gap-4"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
            >
                <Field label="Why" error={form.errors.reason} hint="Such as: checking the invoice they asked about.">
                    <Textarea
                        rows={2}
                        value={form.data.reason}
                        onChange={(event) => form.setData('reason', event.target.value)}
                        aria-invalid={!!form.errors.reason}
                        data-autofocus
                    />
                </Field>
                <Field label="Your password" error={form.errors.password}>
                    <Input
                        type="password"
                        autoComplete="current-password"
                        value={form.data.password}
                        onChange={(event) => form.setData('password', event.target.value)}
                        aria-invalid={!!form.errors.password}
                    />
                </Field>
                <button type="submit" hidden />
            </form>
        </Dialog>
    );
}
