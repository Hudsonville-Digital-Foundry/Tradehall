import { useForm } from '@inertiajs/react';

import { Button, Checkbox, Field, Input, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Props {
    reminders: { enabled: boolean; before_due: number[]; after_due: number[] };
    provider_sends: boolean;
}

const days = (text: string) =>
    text
        .split(/[\s,]+/)
        .filter(Boolean)
        .map(Number);

export default function InvoicingSettings({ reminders, provider_sends }: Props) {
    const form = useForm({
        enabled: reminders.enabled,
        before_due: reminders.before_due.join(', '),
        after_due: reminders.after_due.join(', '),
    });

    return (
        <SettingsLayout title="Invoicing" description="Reminders for invoices coming due and overdue.">
            <Panel title="Payment reminders">
                <form
                    className="space-y-4"
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.transform((data) => ({
                            ...data,
                            before_due: days(data.before_due),
                            after_due: days(data.after_due),
                        }));
                        form.put('/settings/invoicing', { preserveScroll: true });
                    }}
                >
                    {provider_sends && (
                        <p className="rounded-md bg-info/10 px-3 py-2 text-sm text-info">
                            Stripe is sending your invoices, so Stripe sends the reminders too, on the schedule set in
                            the Stripe Dashboard. The overdue days below still start automations and agents.
                        </p>
                    )}
                    <label className="flex items-start gap-3">
                        <Checkbox
                            className="mt-0.5"
                            checked={form.data.enabled}
                            onChange={(event) => form.setData('enabled', event.target.checked)}
                        />
                        <span className="text-sm">
                            <span className="block font-medium text-foreground">
                                Email clients about unpaid invoices
                            </span>
                            <span className="text-muted-foreground">
                                Each reminder goes to the client's contacts once, with a link to pay or view the
                                invoice, and shows on the client's activity.
                            </span>
                        </span>
                    </label>
                    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                        <Field
                            label="Days before the due date"
                            error={form.errors.before_due}
                            hint="Leave empty to skip the coming-due reminder."
                        >
                            <Input
                                value={form.data.before_due}
                                onChange={(event) => form.setData('before_due', event.target.value)}
                                placeholder="3"
                            />
                        </Field>
                        <Field
                            label="Days after the due date"
                            error={form.errors.after_due}
                            hint="Each also fires invoicing.invoice_overdue."
                        >
                            <Input
                                value={form.data.after_due}
                                onChange={(event) => form.setData('after_due', event.target.value)}
                                placeholder="1, 7, 14, 30"
                            />
                        </Field>
                    </div>
                    <Button type="submit" disabled={form.processing}>
                        Save
                    </Button>
                </form>
            </Panel>
        </SettingsLayout>
    );
}
