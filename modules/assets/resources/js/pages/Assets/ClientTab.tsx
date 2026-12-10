import { Link, router, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { Button, ButtonLink, Cell, Dialog, Field, Input, Panel, Table, Textarea } from '@/components/ui';
import ClientLayout from '@/layouts/ClientLayout';
import type { Client } from '@/types';

import { type AssetRow, kindLabels, makeModel, type SiteRow, statusLabels, WarrantyCell } from './shared';

interface Props {
    client: Client;
    assets: AssetRow[];
    sites: SiteRow[];
    can_manage: boolean;
}

export default function ClientAssets({ client, assets, sites, can_manage }: Props) {
    const [editing, setEditing] = useState<SiteRow | 'new' | null>(null);
    const removeSite = (site: SiteRow) => {
        if (confirm(`Remove the site ${site.name}? Its assets stay, without a site.`)) {
            router.delete(`/assets/sites/${site.id}`, { preserveScroll: true });
        }
    };

    return (
        <ClientLayout client={client}>
            <div className="space-y-6">
                <Panel
                    title="Sites"
                    description="The client's locations, such as offices or shops."
                    actions={
                        can_manage && (
                            <Button variant="outline" onClick={() => setEditing('new')}>
                                Add site
                            </Button>
                        )
                    }
                >
                    <Table headers={['Site', 'Address', 'Assets', '']} hideOnPhones={[2]} empty="No sites yet.">
                        {sites.map((site) => (
                            <tr key={site.id}>
                                <Cell>
                                    <div className="font-medium">{site.name}</div>
                                    {site.notes && <div className="text-xs text-muted-foreground">{site.notes}</div>}
                                </Cell>
                                <Cell>
                                    <span className="whitespace-pre-line">{site.address ?? '–'}</span>
                                </Cell>
                                <Cell>{site.assets}</Cell>
                                <Cell className="text-right">
                                    {can_manage && (
                                        <div className="flex justify-end gap-3 text-sm">
                                            <button
                                                type="button"
                                                className="text-primary hover:underline"
                                                onClick={() => setEditing(site)}
                                            >
                                                Edit
                                            </button>
                                            <button
                                                type="button"
                                                className="text-destructive hover:underline"
                                                onClick={() => removeSite(site)}
                                            >
                                                Remove
                                            </button>
                                        </div>
                                    )}
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
                <Panel
                    title="Assets"
                    actions={
                        can_manage && (
                            <div className="flex gap-2">
                                <ButtonLink href={`/assets/imports/create?client=${client.id}`} variant="outline">
                                    Import
                                </ButtonLink>
                                <ButtonLink href={`/assets/create?client=${client.id}`}>New asset</ButtonLink>
                            </div>
                        )
                    }
                >
                    <Table
                        headers={['Asset', 'Kind', 'Assigned to', 'Warranty']}
                        hideOnPhones={[2, 3]}
                        empty="No assets yet."
                    >
                        {assets.map((asset) => (
                            <tr key={asset.id}>
                                <Cell>
                                    <Link
                                        href={`/assets/${asset.id}`}
                                        className="font-medium text-primary hover:underline"
                                    >
                                        {asset.name}
                                    </Link>
                                    <div className="text-xs text-muted-foreground">
                                        {[asset.site, makeModel(asset), asset.serial].filter(Boolean).join(' · ')}
                                    </div>
                                </Cell>
                                <Cell>
                                    {kindLabels[asset.kind]}
                                    {asset.status !== 'in_use' && (
                                        <div className="text-xs text-muted-foreground">
                                            {statusLabels[asset.status]}
                                        </div>
                                    )}
                                </Cell>
                                <Cell>{asset.assigned_to ?? '–'}</Cell>
                                <Cell>
                                    <WarrantyCell asset={asset} />
                                </Cell>
                            </tr>
                        ))}
                    </Table>
                </Panel>
            </div>
            {editing && (
                <SiteDialog
                    clientId={client.id}
                    site={editing === 'new' ? null : editing}
                    onClose={() => setEditing(null)}
                />
            )}
        </ClientLayout>
    );
}

function SiteDialog({ clientId, site, onClose }: { clientId: number; site: SiteRow | null; onClose: () => void }) {
    const form = useForm({
        client_id: clientId,
        name: site?.name ?? '',
        address: site?.address ?? '',
        notes: site?.notes ?? '',
    });

    function submit(event: FormEvent) {
        event.preventDefault();
        const options = { onSuccess: onClose, preserveScroll: true };
        if (site) {
            form.put(`/assets/sites/${site.id}`, options);
        } else {
            form.post('/assets/sites', options);
        }
    }

    return (
        <Dialog
            open
            onClose={onClose}
            title={site ? 'Edit site' : 'Add a site'}
            footer={
                <Button type="submit" form="site-form" disabled={form.processing}>
                    {site ? 'Save' : 'Add site'}
                </Button>
            }
        >
            <form id="site-form" onSubmit={submit} className="space-y-4">
                <Field label="Name" error={form.errors.name} hint="Such as Main office.">
                    <Input value={form.data.name} onChange={(event) => form.setData('name', event.target.value)} />
                </Field>
                <Field label="Address" error={form.errors.address}>
                    <Textarea
                        rows={2}
                        value={form.data.address}
                        onChange={(event) => form.setData('address', event.target.value)}
                    />
                </Field>
                <Field label="Notes" error={form.errors.notes} hint="For staff, such as where the network closet is.">
                    <Textarea
                        rows={2}
                        value={form.data.notes}
                        onChange={(event) => form.setData('notes', event.target.value)}
                    />
                </Field>
            </form>
        </Dialog>
    );
}
