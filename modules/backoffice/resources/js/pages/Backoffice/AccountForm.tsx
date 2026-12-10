import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, Input, PageHeader, Panel, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Account {
    id: number;
    name: string;
    url: string | null;
    login_email: string | null;
    two_factor: string | null;
    paid_with: string | null;
    notes: string | null;
}

type TextKey = 'name' | 'url' | 'login_email' | 'two_factor' | 'paid_with';

export default function AccountForm({ account }: { account: Account | null }) {
    const form = useForm({
        name: account?.name ?? '',
        url: account?.url ?? '',
        login_email: account?.login_email ?? '',
        two_factor: account?.two_factor ?? '',
        paid_with: account?.paid_with ?? '',
        notes: account?.notes ?? '',
    });
    const errors = form.errors as Record<string, string | undefined>;
    const text = (key: TextKey) => ({
        value: form.data[key],
        onChange: (event: React.ChangeEvent<HTMLInputElement>) => form.setData(key, event.target.value),
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        if (account) {
            form.put(`/backoffice/accounts/${account.id}`);
        } else {
            form.post('/backoffice/accounts');
        }
    }

    const title = account ? 'Edit account' : 'New account';

    return (
        <AppLayout title={title}>
            <PageHeader
                title={title}
                description="A vendor your business has an account with. Keep the password in your password manager, not here."
            />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="Account">
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field label="Name" error={errors.name} hint="Such as DigitalOcean or Cloudflare.">
                            <Input {...text('name')} />
                        </Field>
                        <Field label="Sign in at" error={errors.url} hint="Such as https://cloud.digitalocean.com.">
                            <Input {...text('url')} />
                        </Field>
                        <Field label="Login" error={errors.login_email} hint="The email or username it signs in with.">
                            <Input {...text('login_email')} />
                        </Field>
                        <Field
                            label="Two-factor"
                            error={errors.two_factor}
                            hint="Where the second factor lives, such as 1Password."
                        >
                            <Input {...text('two_factor')} />
                        </Field>
                        <Field label="Paid with" error={errors.paid_with} hint="Such as Business card ending 4242.">
                            <Input {...text('paid_with')} />
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Field label="Notes" error={errors.notes} hint="Never put passwords or recovery codes here.">
                            <Textarea
                                rows={4}
                                value={form.data.notes}
                                onChange={(event) => form.setData('notes', event.target.value)}
                            />
                        </Field>
                    </div>
                </Panel>
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        Save
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
