import { router, useForm } from '@inertiajs/react';

import { Button, Checkbox, Dialog, Field, Input, Select, Textarea } from '@/components/ui';
import type { ClientContact, ReplyChannel } from '@/types';

/** Adds a contact to a client, or edits one, including whether they can sign in to the portal. */
export default function ContactDialog({
    clientId,
    contact,
    canInvite,
    open,
    onClose,
}: {
    clientId: number;
    contact: ClientContact | null;
    canInvite: boolean;
    open: boolean;
    onClose: () => void;
}) {
    const form = useForm({
        name: contact?.name ?? '',
        title: contact?.title ?? '',
        email: contact?.email ?? '',
        phone: contact?.phone ?? '',
        notes: contact?.notes ?? '',
        is_primary: contact?.is_primary ?? false,
        is_billing: contact?.is_billing ?? false,
        portal: contact ? contact.portal !== 'off' : false,
        reply_channel: contact?.reply_channel ?? 'email',
    });
    const base = `/clients/${clientId}/contacts`;
    const options = {
        preserveScroll: true,
        onSuccess: () => {
            form.reset();
            onClose();
        },
    };
    const submit = () => (contact ? form.put(`${base}/${contact.id}`, options) : form.post(base, options));
    const remove = () => {
        if (!contact || !window.confirm(`Remove ${contact.name} from this client?`)) return;
        router.delete(`${base}/${contact.id}`, { preserveScroll: true, onSuccess: onClose });
    };
    const portalChanged = contact ? form.data.portal !== (contact.portal !== 'off') : form.data.portal;

    return (
        <Dialog
            open={open}
            onClose={onClose}
            title={contact ? `Edit ${contact.name}` : 'Add a contact'}
            className="sm:max-w-xl"
            footer={
                <>
                    {contact && (
                        <Button variant="ghost" className="mr-auto text-destructive" onClick={remove}>
                            Remove
                        </Button>
                    )}
                    <Button variant="ghost" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button disabled={form.processing} onClick={submit}>
                        {contact ? 'Save contact' : 'Add contact'}
                    </Button>
                </>
            }
        >
            <form
                className="grid gap-4 sm:grid-cols-2"
                onSubmit={(event) => {
                    event.preventDefault();
                    submit();
                }}
            >
                <Field label="Name" error={form.errors.name}>
                    <Input
                        value={form.data.name}
                        onChange={(event) => form.setData('name', event.target.value)}
                        aria-invalid={!!form.errors.name}
                        data-autofocus
                    />
                </Field>
                <Field label="Role" error={form.errors.title} hint="Such as Owner or Office manager.">
                    <Input value={form.data.title} onChange={(event) => form.setData('title', event.target.value)} />
                </Field>
                <Field label="Email" error={form.errors.email}>
                    <Input
                        type="email"
                        value={form.data.email}
                        onChange={(event) => form.setData('email', event.target.value)}
                        aria-invalid={!!form.errors.email}
                    />
                </Field>
                <Field label="Phone" error={form.errors.phone}>
                    <Input
                        type="tel"
                        value={form.data.phone}
                        onChange={(event) => form.setData('phone', event.target.value)}
                    />
                </Field>
                <Field
                    label="Ticket replies by"
                    error={form.errors.reply_channel}
                    hint="For tickets from the portal or that you open. Texted and emailed tickets stay on that channel."
                >
                    <Select
                        value={form.data.reply_channel}
                        onChange={(event) => form.setData('reply_channel', event.target.value as ReplyChannel)}
                        aria-invalid={!!form.errors.reply_channel}
                    >
                        <option value="email">Email</option>
                        <option value="text">Text message</option>
                    </Select>
                </Field>
                <div className="sm:col-span-2">
                    <Field label="Notes" error={form.errors.notes} hint="Staff only.">
                        <Textarea
                            rows={2}
                            value={form.data.notes}
                            onChange={(event) => form.setData('notes', event.target.value)}
                        />
                    </Field>
                </div>
                <div className="space-y-3 sm:col-span-2">
                    <Toggle
                        checked={form.data.is_primary}
                        onChange={(checked) => form.setData('is_primary', checked)}
                        label="Primary contact"
                        hint="The person you go to first. Emails go to them when nobody has a portal login."
                    />
                    <Toggle
                        checked={form.data.is_billing}
                        onChange={(checked) => form.setData('is_billing', checked)}
                        label="Billing contact"
                        hint="Invoices, reminders, and receipts go to billing contacts."
                    />
                    <Toggle
                        checked={form.data.portal}
                        disabled={!canInvite}
                        onChange={(checked) => form.setData('portal', checked)}
                        label="Portal access"
                        hint={
                            !canInvite
                                ? 'Ask someone who manages users to change portal access.'
                                : portalChanged && form.data.portal
                                  ? 'Saving emails them a link to choose a password.'
                                  : portalChanged
                                    ? 'Saving signs them out and turns their login off.'
                                    : 'Lets them sign in to see tickets, invoices, and projects.'
                        }
                    />
                </div>
                <button type="submit" hidden />
            </form>
        </Dialog>
    );
}

function Toggle({
    checked,
    onChange,
    label,
    hint,
    disabled,
}: {
    checked: boolean;
    onChange: (checked: boolean) => void;
    label: string;
    hint: string;
    disabled?: boolean;
}) {
    return (
        <label className="flex items-start gap-3">
            <Checkbox
                className="mt-0.5"
                checked={checked}
                disabled={disabled}
                onChange={(event) => onChange(event.target.checked)}
            />
            <span>
                <span className="block text-sm font-medium text-foreground">{label}</span>
                <span className="block text-xs text-muted-foreground">{hint}</span>
            </span>
        </label>
    );
}
