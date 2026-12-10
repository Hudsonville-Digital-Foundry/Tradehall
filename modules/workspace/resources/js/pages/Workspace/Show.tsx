import { Link, router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import Markdown from '@/components/Markdown';
import {
    Badge,
    Button,
    ButtonLink,
    Cell,
    Checkbox,
    Dialog,
    Field,
    Input,
    PageHeader,
    Panel,
    Select,
    Table,
} from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, formatDateTime } from '@/lib/format';

import {
    BillingCell,
    type BillsAs,
    type CustomerRow,
    type Plan,
    planLabels,
    seatsLabel,
    type SubscriptionRow,
    SyncCell,
} from './shared';

interface AgreementOption {
    id: number;
    name: string;
    pricing: 'flat' | 'per_user' | 'per_device';
    quantity: number;
    lines: string[];
}

interface GoogleUser {
    id: number;
    name: string;
    email: string;
    suspended: boolean;
    archived: boolean;
    admin: boolean;
    licenses: string[];
    enrolled_2sv: boolean;
    enforced_2sv: boolean;
    last_login_at: string | null;
}

interface Google {
    account_connected: boolean;
    client_id: string | null;
    scopes: string;
    summary: {
        users: number;
        licensed: number;
        without_2sv: number;
        not_enforced: number;
        suspended_licensed: number;
        admins: number;
    };
    users: GoogleUser[];
}

interface Props {
    customer: CustomerRow & { notes: string | null; notes_html: string };
    can_manage: boolean;
    agreements: AgreementOption[];
    google: Google;
}

function Copyable({ value }: { value: string }) {
    const [copied, setCopied] = useState(false);

    return (
        <span className="inline-flex flex-wrap items-center gap-2">
            <code className="rounded bg-muted px-1.5 py-0.5 text-xs break-all">{value}</code>
            <button
                type="button"
                className="text-xs text-primary hover:underline"
                onClick={() => {
                    void navigator.clipboard.writeText(value);
                    setCopied(true);
                }}
            >
                {copied ? 'Copied' : 'Copy'}
            </button>
        </span>
    );
}

function GooglePanel({ customer, google, can_manage }: { customer: CustomerRow; google: Google; can_manage: boolean }) {
    const errors = usePage().props.errors as Record<string, string | undefined>;
    const connected = Boolean(customer.connected_at);
    const active = (u: GoogleUser) => !u.suspended && !u.archived;
    const flagged = google.users.filter((u) => u.licenses.length > 0 && (!active(u) || !u.enrolled_2sv));

    return (
        <Panel
            title="Google"
            description={
                customer.synced_at
                    ? `Last read ${formatDateTime(customer.synced_at)}. Reads again every morning.`
                    : "Read the account's users, licenses, and 2-Step Verification, read-only."
            }
            actions={
                can_manage &&
                google.account_connected &&
                customer.admin_email && (
                    <Button
                        variant="outline"
                        onClick={() => router.post(`/workspace/${customer.id}/syncs`, {}, { preserveScroll: true })}
                    >
                        {connected ? 'Sync now' : 'Check connection'}
                    </Button>
                )
            }
        >
            {errors.google && <p className="mb-3 text-sm text-destructive">{errors.google}</p>}
            {customer.sync_error && !errors.google && (
                <p className="mb-3 text-sm text-destructive">{customer.sync_error}</p>
            )}
            {!google.account_connected && (
                <p className="text-sm text-muted-foreground">
                    Connect the Google Workspace service account on{' '}
                    <Link href="/settings/integrations" className="text-primary hover:underline">
                        Settings › Integrations
                    </Link>{' '}
                    first.
                </p>
            )}
            {google.account_connected && !connected && (
                <div className="space-y-2 text-sm text-muted-foreground">
                    <p>
                        In {customer.domain}'s Admin console, go to Security › Access and data control › API controls ›
                        Domain-wide delegation, choose Add new, and enter:
                    </p>
                    <p>
                        Client ID: <Copyable value={google.client_id ?? ''} />
                    </p>
                    <p>
                        OAuth scopes: <Copyable value={google.scopes} />
                    </p>
                    <p>
                        {customer.admin_email
                            ? 'Then press Check connection. Google can take a few minutes to apply it.'
                            : 'Then edit this account and name a super admin to act as.'}
                    </p>
                </div>
            )}
            {google.summary.users > 0 && (
                <>
                    <dl className="grid gap-4 sm:grid-cols-4">
                        <Detail label="Users">{google.summary.users}</Detail>
                        <Detail label="Licensed">{google.summary.licensed}</Detail>
                        <Detail label="Without 2-Step Verification">
                            <span className={google.summary.without_2sv > 0 ? 'text-destructive' : ''}>
                                {google.summary.without_2sv}
                            </span>
                        </Detail>
                        <Detail label="Not required to use it">
                            <span className={google.summary.not_enforced > 0 ? 'text-warning' : ''}>
                                {google.summary.not_enforced}
                            </span>
                        </Detail>
                    </dl>
                    {google.summary.not_enforced > 0 && (
                        <p className="mt-3 text-xs text-muted-foreground">
                            Require 2-Step Verification in the Admin console under Security › Authentication › 2-step
                            verification, so no one can turn it off.
                        </p>
                    )}
                    {flagged.length > 0 && (
                        <div className="mt-4">
                            <Table headers={['User', 'Licenses', 'Needs']} hideOnPhones={[2]} empty="">
                                {flagged.map((u) => (
                                    <tr key={u.id}>
                                        <Cell>
                                            <div className="font-medium">{u.name}</div>
                                            <div className="text-xs text-muted-foreground">{u.email}</div>
                                        </Cell>
                                        <Cell>{u.licenses.join(', ')}</Cell>
                                        <Cell>
                                            {!active(u) ? (
                                                <Badge tone="warn">
                                                    {u.archived ? 'Archived' : 'Suspended'}, free its license
                                                </Badge>
                                            ) : (
                                                <Badge tone="bad">No 2-Step Verification</Badge>
                                            )}
                                        </Cell>
                                    </tr>
                                ))}
                            </Table>
                        </div>
                    )}
                </>
            )}
        </Panel>
    );
}

function Detail({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm break-words text-foreground">{children}</dd>
        </div>
    );
}

function SubscriptionDialog({
    customer,
    subscription,
    agreements,
    onClose,
}: {
    customer: CustomerRow;
    subscription: SubscriptionRow | null;
    agreements: AgreementOption[];
    onClose: () => void;
}) {
    const form = useForm({
        product: subscription?.product ?? '',
        sku: subscription?.sku ?? '',
        seats: String(subscription?.seats ?? 1),
        assigned:
            subscription?.assigned === null || subscription?.assigned === undefined
                ? ''
                : String(subscription.assigned),
        plan: (subscription?.plan ?? 'flexible') as Plan,
        renews_on: subscription?.renews_on ?? '',
        auto_renew: subscription?.auto_renew ?? true,
        cost: subscription?.cost ?? '',
        agreement_id: subscription?.agreement_id ? String(subscription.agreement_id) : '',
        bills_as: (subscription?.bills_as ?? 'none') as BillsAs,
        line: subscription?.line ?? '',
    });
    const errors = form.errors as Record<string, string | undefined>;
    const agreement = agreements.find((a) => String(a.id) === form.data.agreement_id);

    function submit(event: FormEvent) {
        event.preventDefault();
        form.transform((data) => ({
            ...data,
            seats: Number(data.seats),
            assigned: data.assigned === '' ? null : Number(data.assigned),
            renews_on: data.renews_on || null,
            cost: data.cost === '' ? null : data.cost,
            agreement_id: data.agreement_id && data.bills_as !== 'none' ? Number(data.agreement_id) : null,
            bills_as: data.agreement_id ? data.bills_as : 'none',
        }));
        const options = { onSuccess: onClose, preserveScroll: true };
        if (subscription) {
            form.put(`/workspace/${customer.id}/subscriptions/${subscription.id}`, options);
        } else {
            form.post(`/workspace/${customer.id}/subscriptions`, options);
        }
    }

    return (
        <Dialog
            open
            onClose={onClose}
            title={subscription ? 'Edit subscription' : 'Add a subscription'}
            footer={
                <Button type="submit" form="subscription-form" disabled={form.processing}>
                    {subscription ? 'Save' : 'Add subscription'}
                </Button>
            }
        >
            <form id="subscription-form" onSubmit={submit} className="space-y-4">
                <div className="grid gap-4 sm:grid-cols-2">
                    <Field label="License" error={errors.product}>
                        <Input
                            placeholder="Google Workspace Business Standard"
                            value={form.data.product}
                            onChange={(event) => form.setData('product', event.target.value)}
                        />
                    </Field>
                    <Field label="SKU" error={errors.sku} hint="Optional, such as 1010020028.">
                        <Input value={form.data.sku} onChange={(event) => form.setData('sku', event.target.value)} />
                    </Field>
                    <Field label="Seats" error={errors.seats}>
                        <Input
                            type="number"
                            min={0}
                            value={form.data.seats}
                            onChange={(event) => form.setData('seats', event.target.value)}
                        />
                    </Field>
                    <Field label="In use" error={errors.assigned} hint="Optional.">
                        <Input
                            type="number"
                            min={0}
                            value={form.data.assigned}
                            onChange={(event) => form.setData('assigned', event.target.value)}
                        />
                    </Field>
                    <Field label="Plan" error={errors.plan}>
                        <Select
                            value={form.data.plan}
                            onChange={(event) => form.setData('plan', event.target.value as Plan)}
                        >
                            {Object.entries(planLabels).map(([value, label]) => (
                                <option key={value} value={value}>
                                    {label}
                                </option>
                            ))}
                        </Select>
                    </Field>
                    <Field
                        label="Renews on"
                        error={errors.renews_on}
                        hint={form.data.plan === 'flexible' ? undefined : 'Reminders go out 30, 7, and 1 days before.'}
                    >
                        <Input
                            type="date"
                            value={form.data.renews_on}
                            onChange={(event) => form.setData('renews_on', event.target.value)}
                        />
                    </Field>
                    <Field label="Your cost per seat, monthly" error={errors.cost} hint="Optional. Staff only.">
                        <Input
                            inputMode="decimal"
                            value={form.data.cost}
                            onChange={(event) => form.setData('cost', event.target.value)}
                        />
                    </Field>
                </div>
                <label className="flex items-center gap-3 text-sm">
                    <Checkbox
                        checked={form.data.auto_renew}
                        onChange={(event) => form.setData('auto_renew', event.target.checked)}
                    />
                    Renews by itself
                </label>
                {agreements.length > 0 && (
                    <div className="space-y-4 border-t pt-4">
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
                                {agreements.map((a) => (
                                    <option key={a.id} value={a.id}>
                                        {a.name}
                                    </option>
                                ))}
                            </Select>
                        </Field>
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
                )}
            </form>
        </Dialog>
    );
}

export default function CustomerShow({ customer, can_manage, agreements, google }: Props) {
    const [editing, setEditing] = useState<SubscriptionRow | 'new' | null>(null);
    const remove = () => {
        if (confirm(`Remove ${customer.name}? Its subscriptions go too. Agreements keep billing what they do.`)) {
            router.delete(`/workspace/${customer.id}`);
        }
    };
    const removeSubscription = (subscription: SubscriptionRow) => {
        if (confirm(`Remove ${subscription.product}? Its agreement keeps billing what it does.`)) {
            router.delete(`/workspace/${customer.id}/subscriptions/${subscription.id}`, { preserveScroll: true });
        }
    };

    return (
        <AppLayout title={customer.name}>
            <PageHeader
                title={customer.name}
                description={
                    <>
                        <Link href={`/clients/${customer.client_id}`} className="text-primary hover:underline">
                            {customer.client?.name}
                        </Link>{' '}
                        · {customer.domain}
                    </>
                }
                actions={
                    can_manage && (
                        <>
                            <ButtonLink variant="outline" href={`/workspace/${customer.id}/edit`}>
                                Edit
                            </ButtonLink>
                            <Button variant="ghost" onClick={remove}>
                                Remove
                            </Button>
                        </>
                    )
                }
            />
            <div className="grid gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <Panel
                        title="Subscriptions"
                        actions={can_manage && <Button onClick={() => setEditing('new')}>Add subscription</Button>}
                    >
                        <Table
                            headers={['License', 'Seats', 'Renews', 'Billed on', '']}
                            hideOnPhones={[3, 4]}
                            empty="No subscriptions yet."
                        >
                            {customer.subscriptions.map((subscription) => (
                                <tr key={subscription.id}>
                                    <Cell>
                                        <div className="font-medium">{subscription.product}</div>
                                        <div className="text-xs text-muted-foreground">
                                            {[
                                                planLabels[subscription.plan],
                                                subscription.sku,
                                                subscription.cost && `$${subscription.cost} a seat`,
                                            ]
                                                .filter(Boolean)
                                                .join(' · ')}
                                        </div>
                                    </Cell>
                                    <Cell>
                                        {seatsLabel(subscription)}
                                        {(subscription.unused ?? 0) > 0 && (
                                            <div className="text-xs text-warning">{subscription.unused} unused</div>
                                        )}
                                    </Cell>
                                    <Cell>
                                        {subscription.renews_on ? formatDate(subscription.renews_on) : '–'}
                                        {!subscription.auto_renew && (
                                            <div className="text-xs text-muted-foreground">Doesn't renew by itself</div>
                                        )}
                                    </Cell>
                                    <Cell>
                                        <BillingCell subscription={subscription} />
                                    </Cell>
                                    <Cell>
                                        {can_manage && (
                                            <div className="flex justify-end gap-1">
                                                <Button
                                                    size="sm"
                                                    variant="ghost"
                                                    onClick={() => setEditing(subscription)}
                                                >
                                                    Edit
                                                </Button>
                                                <Button
                                                    size="sm"
                                                    variant="ghost"
                                                    onClick={() => removeSubscription(subscription)}
                                                >
                                                    Remove
                                                </Button>
                                            </div>
                                        )}
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                    <GooglePanel customer={customer} google={google} can_manage={can_manage} />
                </div>
                <div className="space-y-6">
                    <Panel title="Details">
                        <dl className="space-y-3">
                            <Detail label="Admin to act as">
                                {customer.admin_email ?? <span className="text-muted-foreground">None yet</span>}
                            </Detail>
                            <Detail label="Google sync">
                                <SyncCell customer={customer} />
                            </Detail>
                            {customer.google_id && <Detail label="Customer ID">{customer.google_id}</Detail>}
                            <Detail label="Seats">
                                {customer.seats}, {customer.unused} unused
                            </Detail>
                            <Detail label="Client portal">{customer.portal_visible ? 'Shown' : 'Hidden'}</Detail>
                        </dl>
                        {customer.notes && (
                            <div className="mt-4 border-t pt-4">
                                <Markdown html={customer.notes_html} />
                            </div>
                        )}
                    </Panel>
                </div>
            </div>
            {editing && (
                <SubscriptionDialog
                    customer={customer}
                    subscription={editing === 'new' ? null : editing}
                    agreements={agreements}
                    onClose={() => setEditing(null)}
                />
            )}
        </AppLayout>
    );
}
