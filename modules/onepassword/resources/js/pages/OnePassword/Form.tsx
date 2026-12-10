import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Checkbox, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type AccountRow, type BillsAs, type Cycle, type Plan, planLabels, type Region, regionLabels } from './shared';

interface AgreementOption {
    id: number;
    name: string;
    pricing: 'flat' | 'per_user' | 'per_device';
    quantity: number;
    lines: string[];
}

interface Props {
    account: (AccountRow & { notes: string | null }) | null;
    clients: { id: number; name: string }[];
    client_id: number | null;
    agreements: Record<string, AgreementOption[]>;
}

export default function AccountForm({ account, clients, client_id, agreements }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        name: account?.name ?? '',
        sign_in_address: account?.sign_in_address ?? '',
        region: (account?.region ?? 'com') as Region,
        plan: (account?.plan ?? 'business') as Plan,
        account_uuid: account?.account_uuid ?? '',
        oauth_client_id: account?.oauth_client_id ?? '',
        client_secret: '',
        seats: String(account?.seats ?? 1),
        billing: (account?.billing ?? 'monthly') as Cycle,
        renews_on: account?.renews_on ?? '',
        cost: account?.cost ?? '',
        agreement_id: account?.agreement_id ? String(account.agreement_id) : '',
        bills_as: (account?.bills_as ?? 'none') as BillsAs,
        line: account?.line ?? '',
        seats_follow_active: account?.seats_follow_active ?? false,
        notes: account?.notes ?? '',
    });
    const errors = form.errors as Record<string, string | undefined>;
    const options = agreements[form.data.client_id] ?? [];
    const agreement = options.find((a) => String(a.id) === form.data.agreement_id);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            client_id: Number(data.client_id),
            seats: Number(data.seats),
            renews_on: data.renews_on || null,
            cost: data.cost === '' ? null : data.cost,
            client_secret: data.client_secret === '' ? null : data.client_secret,
            agreement_id: data.agreement_id && data.bills_as !== 'none' ? Number(data.agreement_id) : null,
            bills_as: data.agreement_id ? data.bills_as : 'none',
        }));
        if (account) {
            form.put(`/1password/${account.id}`);
        } else {
            form.post('/1password');
        }
    }

    const title = account ? 'Edit account' : 'New 1Password account';
    const canSync = form.data.plan !== 'teams';

    return (
        <AppLayout title={title}>
            <PageHeader
                title={title}
                description="A client's 1Password account that you pay for. Keep its admin passwords in 1Password, not here."
            />
            <form onSubmit={submit} className="space-y-6">
                <Panel title="Account">
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field label="Client" error={errors.client_id}>
                            <Select
                                value={form.data.client_id}
                                onChange={(event) => form.setData('client_id', event.target.value)}
                            >
                                <option value="">Choose a client</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Name" error={errors.name}>
                            <Input
                                value={form.data.name}
                                onChange={(event) => form.setData('name', event.target.value)}
                            />
                        </Field>
                        <Field label="Plan" error={errors.plan}>
                            <Select
                                value={form.data.plan}
                                onChange={(event) => form.setData('plan', event.target.value as Plan)}
                            >
                                {Object.entries(planLabels).map(([value, label]) => (
                                    <option key={value} value={value}>
                                        1Password {label}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        <Field label="Sign-in address" error={errors.sign_in_address} hint="Optional.">
                            <Input
                                placeholder="creekside.1password.com"
                                value={form.data.sign_in_address}
                                onChange={(event) => form.setData('sign_in_address', event.target.value)}
                            />
                        </Field>
                    </div>
                    <div className="mt-4">
                        <Field label="Notes" error={errors.notes} hint="For staff only.">
                            <Textarea
                                rows={3}
                                value={form.data.notes}
                                onChange={(event) => form.setData('notes', event.target.value)}
                            />
                        </Field>
                    </div>
                </Panel>

                <Panel
                    title="Seats and billing"
                    description="What you pay 1Password, and how the seats reach the client's agreement."
                >
                    <div className="grid items-start gap-4 md:grid-cols-2">
                        <Field label="Seats you pay for" error={errors.seats}>
                            <Input
                                type="number"
                                min={0}
                                value={form.data.seats}
                                onChange={(event) => form.setData('seats', event.target.value)}
                            />
                        </Field>
                        <Field label="Your cost per seat, monthly" error={errors.cost} hint="Optional. Staff only.">
                            <Input
                                inputMode="decimal"
                                placeholder="7.99"
                                value={form.data.cost}
                                onChange={(event) => form.setData('cost', event.target.value)}
                            />
                        </Field>
                        <Field label="1Password bills you" error={errors.billing}>
                            <Select
                                value={form.data.billing}
                                onChange={(event) => form.setData('billing', event.target.value as Cycle)}
                            >
                                <option value="monthly">Monthly</option>
                                <option value="annual">Yearly</option>
                            </Select>
                        </Field>
                        <Field label="Renews on" error={errors.renews_on} hint="Optional.">
                            <Input
                                type="date"
                                value={form.data.renews_on}
                                onChange={(event) => form.setData('renews_on', event.target.value)}
                            />
                        </Field>
                        {options.length > 0 && (
                            <Field
                                label="Bill the seats on"
                                error={errors.agreement_id}
                                hint="The agreement's count follows the seats from its next bill."
                            >
                                <Select
                                    value={form.data.agreement_id}
                                    onChange={(event) => form.setData('agreement_id', event.target.value)}
                                >
                                    <option value="">No agreement</option>
                                    {options.map((a) => (
                                        <option key={a.id} value={a.id}>
                                            {a.name}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                        )}
                        {agreement && (
                            <Field label="As" error={errors.bills_as}>
                                <Select
                                    value={form.data.bills_as}
                                    onChange={(event) => form.setData('bills_as', event.target.value as BillsAs)}
                                >
                                    <option value="none">Don't change the agreement</option>
                                    {agreement.pricing === 'per_user' && <option value="users">Its user count</option>}
                                    {agreement.lines.length > 0 && <option value="line">One of its add-ons</option>}
                                </Select>
                            </Field>
                        )}
                        {agreement && form.data.bills_as === 'line' && (
                            <Field label="Add-on" error={errors.line}>
                                <Select
                                    value={form.data.line}
                                    onChange={(event) => form.setData('line', event.target.value)}
                                >
                                    <option value="">Choose an add-on</option>
                                    {agreement.lines.map((line) => (
                                        <option key={line} value={line}>
                                            {line}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                        )}
                    </div>
                    {form.data.client_id && options.length === 0 && (
                        <p className="mt-3 text-sm text-muted-foreground">
                            The client has no current agreement you can change, so the seats aren't billed anywhere.
                        </p>
                    )}
                    {canSync && (
                        <label className="mt-4 flex items-start gap-3 text-sm">
                            <Checkbox
                                className="mt-0.5"
                                checked={form.data.seats_follow_active}
                                onChange={(event) => form.setData('seats_follow_active', event.target.checked)}
                            />
                            <span>
                                <span className="font-medium text-foreground">
                                    Let syncs set seats to the active users
                                </span>
                                <span className="block text-muted-foreground">
                                    Right when 1Password bills you monthly for the people in the account. Each sync sets
                                    the seats to that count, and any agreement they bill follows. Off, syncs only fill
                                    in how many are in use.
                                </span>
                            </span>
                        </label>
                    )}
                </Panel>

                {canSync && (
                    <Panel
                        title="Connection"
                        description="Optional. Lets Tradehall read who has access, read-only, every morning."
                    >
                        <ol className="mb-4 list-decimal space-y-1 pl-5 text-sm text-muted-foreground">
                            <li>
                                Sign in to the client's account in a browser as an owner or administrator. The account
                                ID is the 26 characters in the address after <code>/app#/</code>.
                            </li>
                            <li>
                                Go to Integrations › Directory › OAuth Application, pick Client credentials, and give it
                                only the View users scope.
                            </li>
                            <li>Copy the client ID and client secret here. 1Password shows the secret once.</li>
                        </ol>
                        <div className="grid items-start gap-4 md:grid-cols-2">
                            <Field label="Region" error={errors.region}>
                                <Select
                                    value={form.data.region}
                                    onChange={(event) => form.setData('region', event.target.value as Region)}
                                >
                                    {Object.entries(regionLabels).map(([value, label]) => (
                                        <option key={value} value={value}>
                                            {label}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                            <Field label="Account ID" error={errors.account_uuid}>
                                <Input
                                    placeholder="WX52YXL2MVEPBK43P3R4XMWKXI"
                                    value={form.data.account_uuid}
                                    onChange={(event) => form.setData('account_uuid', event.target.value)}
                                />
                            </Field>
                            <Field label="Client ID" error={errors.oauth_client_id}>
                                <Input
                                    value={form.data.oauth_client_id}
                                    onChange={(event) => form.setData('oauth_client_id', event.target.value)}
                                />
                            </Field>
                            <Field
                                label="Client secret"
                                error={errors.client_secret}
                                hint={
                                    account?.has_secret
                                        ? 'Saved and encrypted. Leave blank to keep it.'
                                        : 'Encrypted when saved.'
                                }
                            >
                                <Input
                                    type="password"
                                    autoComplete="off"
                                    value={form.data.client_secret}
                                    onChange={(event) => form.setData('client_secret', event.target.value)}
                                />
                            </Field>
                        </div>
                    </Panel>
                )}
                <div className="flex justify-end">
                    <Button type="submit" disabled={form.processing}>
                        {account ? 'Save changes' : 'Add account'}
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
