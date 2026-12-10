import { Link, router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import Markdown from '@/components/Markdown';
import {
    Badge,
    Button,
    ButtonLink,
    buttonVariants,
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
    AccessCell,
    BillingCell,
    type BillsAs,
    seatsLabel,
    type SubscriptionRow,
    type Term,
    termLabels,
    type TenantRow,
} from './shared';

interface AgreementOption {
    id: number;
    name: string;
    pricing: 'flat' | 'per_user' | 'per_device';
    quantity: number;
    lines: string[];
}

interface GraphUser {
    id: number;
    name: string;
    user_principal_name: string;
    enabled: boolean;
    licenses: string[];
    mfa_registered: boolean | null;
    admin: boolean | null;
}

interface Graph {
    app_connected: boolean;
    consent_url: string | null;
    summary: {
        users: number;
        licensed: number;
        without_mfa: number;
        mfa_known: boolean;
        disabled_licensed: number;
        admins: number;
    };
    users: GraphUser[];
}

interface Props {
    tenant: TenantRow & { notes: string | null; notes_html: string };
    can_manage: boolean;
    agreements: AgreementOption[];
    graph: Graph;
}

function GraphPanel({ tenant, graph, can_manage }: { tenant: TenantRow; graph: Graph; can_manage: boolean }) {
    const errors = usePage().props.errors as Record<string, string | undefined>;
    const [copied, setCopied] = useState(false);
    const connected = Boolean(tenant.graph_consented_at);
    const flagged = graph.users.filter((u) => u.licenses.length > 0 && (!u.enabled || u.mfa_registered === false));

    return (
        <Panel
            title="Microsoft Graph"
            description={
                connected
                    ? tenant.graph_synced_at
                        ? `Last read ${formatDateTime(tenant.graph_synced_at)}. Reads again every morning.`
                        : 'Connected. Not read yet.'
                    : 'Connect the tenant to read its licenses, users, and MFA, read-only.'
            }
            actions={
                can_manage &&
                (connected ? (
                    <Button
                        variant="outline"
                        onClick={() => router.post(`/m365/${tenant.id}/syncs`, {}, { preserveScroll: true })}
                    >
                        Sync now
                    </Button>
                ) : (
                    graph.app_connected && (
                        <div className="flex gap-2">
                            <Button
                                variant="outline"
                                onClick={() => router.post(`/m365/${tenant.id}/syncs`, {}, { preserveScroll: true })}
                            >
                                Check connection
                            </Button>
                            <a className={buttonVariants({})} href={`/m365/${tenant.id}/consent`}>
                                Connect tenant
                            </a>
                        </div>
                    )
                ))
            }
        >
            {errors.graph && <p className="mb-3 text-sm text-destructive">{errors.graph}</p>}
            {tenant.graph_error && <p className="mb-3 text-sm text-destructive">{tenant.graph_error}</p>}
            {!graph.app_connected && (
                <p className="text-sm text-muted-foreground">
                    Connect the Microsoft 365 app on{' '}
                    <Link href="/settings/integrations" className="text-primary hover:underline">
                        Settings › Integrations
                    </Link>{' '}
                    first.
                </p>
            )}
            {!connected && graph.consent_url && (
                <div className="text-sm text-muted-foreground">
                    Connecting needs an admin of the tenant: you, through GDAP with the Privileged Role Administrator
                    role, or the client's global admin.{' '}
                    <button
                        type="button"
                        className="text-primary hover:underline"
                        onClick={() => {
                            void navigator.clipboard.writeText(graph.consent_url ?? '');
                            setCopied(true);
                        }}
                    >
                        {copied ? 'Link copied' : 'Copy the link to send them'}
                    </button>
                    . Once they approve, press Check connection.
                </div>
            )}
            {connected && graph.summary.users > 0 && (
                <>
                    <dl className="grid gap-4 sm:grid-cols-4">
                        <Detail label="Users">{graph.summary.users}</Detail>
                        <Detail label="Licensed">{graph.summary.licensed}</Detail>
                        <Detail label="Without MFA">
                            {graph.summary.mfa_known ? (
                                <span className={graph.summary.without_mfa > 0 ? 'text-destructive' : ''}>
                                    {graph.summary.without_mfa}
                                </span>
                            ) : (
                                <span className="text-muted-foreground">Needs Entra ID P1</span>
                            )}
                        </Detail>
                        <Detail label="Disabled, still licensed">
                            <span className={graph.summary.disabled_licensed > 0 ? 'text-warning' : ''}>
                                {graph.summary.disabled_licensed}
                            </span>
                        </Detail>
                    </dl>
                    {flagged.length > 0 && (
                        <div className="mt-4">
                            <Table headers={['User', 'Licenses', 'Needs']} hideOnPhones={[2]} empty="">
                                {flagged.map((u) => (
                                    <tr key={u.id}>
                                        <Cell>
                                            <div className="font-medium">{u.name}</div>
                                            <div className="text-xs text-muted-foreground">{u.user_principal_name}</div>
                                        </Cell>
                                        <Cell>{u.licenses.join(', ')}</Cell>
                                        <Cell>
                                            {!u.enabled ? (
                                                <Badge tone="warn">Disabled, free its license</Badge>
                                            ) : (
                                                <Badge tone="bad">No MFA</Badge>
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
    tenant,
    subscription,
    agreements,
    onClose,
}: {
    tenant: TenantRow;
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
        term: (subscription?.term ?? 'monthly') as Term,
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
            form.put(`/m365/${tenant.id}/subscriptions/${subscription.id}`, options);
        } else {
            form.post(`/m365/${tenant.id}/subscriptions`, options);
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
                            placeholder="Microsoft 365 Business Premium"
                            value={form.data.product}
                            onChange={(event) => form.setData('product', event.target.value)}
                        />
                    </Field>
                    <Field label="SKU" error={errors.sku} hint="Optional, such as SPB.">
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
                    <Field label="Term" error={errors.term}>
                        <Select
                            value={form.data.term}
                            onChange={(event) => form.setData('term', event.target.value as Term)}
                        >
                            {Object.entries(termLabels).map(([value, label]) => (
                                <option key={value} value={value}>
                                    {label}
                                </option>
                            ))}
                        </Select>
                    </Field>
                    <Field
                        label="Renews on"
                        error={errors.renews_on}
                        hint={form.data.term === 'monthly' ? undefined : 'Reminders go out 30, 7, and 1 days before.'}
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

export default function TenantShow({ tenant, can_manage, agreements, graph }: Props) {
    const [editing, setEditing] = useState<SubscriptionRow | 'new' | null>(null);
    const remove = () => {
        if (confirm(`Remove ${tenant.name}? Its subscriptions go too. Agreements keep billing what they do.`)) {
            router.delete(`/m365/${tenant.id}`);
        }
    };
    const removeSubscription = (subscription: SubscriptionRow) => {
        if (confirm(`Remove ${subscription.product}? Its agreement keeps billing what it does.`)) {
            router.delete(`/m365/${tenant.id}/subscriptions/${subscription.id}`, { preserveScroll: true });
        }
    };

    return (
        <AppLayout title={tenant.name}>
            <PageHeader
                title={tenant.name}
                description={
                    <>
                        <Link href={`/clients/${tenant.client_id}`} className="text-primary hover:underline">
                            {tenant.client?.name}
                        </Link>{' '}
                        · {tenant.domain}
                    </>
                }
                actions={
                    can_manage && (
                        <>
                            <ButtonLink variant="outline" href={`/m365/${tenant.id}/edit`}>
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
                            {tenant.subscriptions.map((subscription) => (
                                <tr key={subscription.id}>
                                    <Cell>
                                        <div className="font-medium">{subscription.product}</div>
                                        <div className="text-xs text-muted-foreground">
                                            {[
                                                termLabels[subscription.term],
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
                                        {subscription.microsoft_seats != null &&
                                            subscription.microsoft_seats !== subscription.seats && (
                                                <div className="text-xs text-destructive">
                                                    Microsoft says {subscription.microsoft_seats}
                                                </div>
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
                    <GraphPanel tenant={tenant} graph={graph} can_manage={can_manage} />
                </div>
                <div className="space-y-6">
                    <Panel title="Details">
                        <dl className="space-y-3">
                            <Detail label="Admin access">
                                <AccessCell tenant={tenant} />
                            </Detail>
                            {tenant.tenant_id && <Detail label="Tenant ID">{tenant.tenant_id}</Detail>}
                            <Detail label="Seats">
                                {tenant.seats}, {tenant.unused} unused
                            </Detail>
                            <Detail label="Client portal">{tenant.portal_visible ? 'Shown' : 'Hidden'}</Detail>
                        </dl>
                        {tenant.notes && (
                            <div className="mt-4 border-t pt-4">
                                <Markdown html={tenant.notes_html} />
                            </div>
                        )}
                    </Panel>
                </div>
            </div>
            {editing && (
                <SubscriptionDialog
                    tenant={tenant}
                    subscription={editing === 'new' ? null : editing}
                    agreements={agreements}
                    onClose={() => setEditing(null)}
                />
            )}
        </AppLayout>
    );
}
