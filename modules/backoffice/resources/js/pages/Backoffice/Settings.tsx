import { useForm } from '@inertiajs/react';

import { Button, Field, Input, Panel, Select } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Props {
    options: { company_client_id: number | null; revenue_goal: string; stripe_publishable_key: string };
    clients: { id: number; name: string }[];
}

export default function BackofficeSettings({ options, clients }: Props) {
    const form = useForm({
        company_client_id: options.company_client_id ? String(options.company_client_id) : '',
        revenue_goal: Number(options.revenue_goal) ? options.revenue_goal : '',
        stripe_publishable_key: options.stripe_publishable_key ?? '',
    });
    const errors = form.errors as Record<string, string | undefined>;

    return (
        <SettingsLayout
            title="Back office"
            description="The client record that stands for your business, the monthly revenue you're working toward, and the Stripe key for linking a bank."
        >
            <Panel title="Your business">
                <form
                    className="space-y-4"
                    onSubmit={(event) => {
                        event.preventDefault();
                        form.transform((data) => ({
                            company_client_id: data.company_client_id ? Number(data.company_client_id) : null,
                            revenue_goal: data.revenue_goal || '0',
                            stripe_publishable_key: data.stripe_publishable_key,
                        }));
                        form.put('/settings/backoffice');
                    }}
                >
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field
                            label="Business client record"
                            error={errors.company_client_id}
                            hint="Add your own business as a client, then pick it here. Its equipment and domains show on the back office page."
                        >
                            <Select
                                value={form.data.company_client_id}
                                onChange={(event) => form.setData('company_client_id', event.target.value)}
                            >
                                <option value="">None</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field
                            label="Monthly revenue goal"
                            error={errors.revenue_goal}
                            hint="Recurring revenue a month you're working toward. Leave empty to hide the goal."
                        >
                            <Input
                                inputMode="decimal"
                                value={form.data.revenue_goal}
                                onChange={(event) => form.setData('revenue_goal', event.target.value)}
                            />
                        </Field>
                    </div>
                    <Field
                        label="Stripe publishable key"
                        error={errors.stripe_publishable_key}
                        hint="Opens Stripe's bank sign-in when you link a bank under Back office, Bank. Find it in Stripe under Developers, API keys; it starts with pk_live_ or pk_test_ and isn't a secret."
                    >
                        <Input
                            value={form.data.stripe_publishable_key}
                            onChange={(event) => form.setData('stripe_publishable_key', event.target.value)}
                            placeholder="pk_live_…"
                            autoComplete="off"
                        />
                    </Field>
                    <div className="flex justify-end">
                        <Button type="submit" disabled={form.processing}>
                            Save
                        </Button>
                    </div>
                </form>
            </Panel>
        </SettingsLayout>
    );
}
