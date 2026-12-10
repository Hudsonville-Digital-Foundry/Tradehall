import { Link } from '@inertiajs/react';
import { useState } from 'react';

import { ButtonLink, Cell, Checkbox, Input, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type AssetRow, kindLabels, makeModel, statusLabels, WarrantyCell } from './shared';

export default function AssetsIndex({
    assets,
    can_manage,
    warranty,
}: {
    assets: AssetRow[];
    can_manage: boolean;
    warranty: string;
}) {
    const [query, setQuery] = useState('');
    const [showRetired, setShowRetired] = useState(false);
    const needle = query.trim().toLowerCase();
    const shown = assets.filter(
        (asset) =>
            (showRetired || asset.status !== 'retired') &&
            (needle === '' ||
                [asset.name, asset.serial, asset.model, asset.assigned_to, asset.client?.name, asset.site]
                    .filter(Boolean)
                    .some((value) => String(value).toLowerCase().includes(needle))),
    );

    return (
        <AppLayout title="Assets">
            <PageHeader
                title={warranty === 'ending' ? 'Warranties ending' : 'Assets'}
                description="Client equipment, where it is, who uses it, and when its warranty ends."
                actions={
                    can_manage && (
                        <div className="flex gap-2">
                            <ButtonLink href="/assets/imports/create" variant="outline">
                                Import
                            </ButtonLink>
                            <ButtonLink href="/assets/create">New asset</ButtonLink>
                        </div>
                    )
                }
            />
            <Panel>
                <div className="mb-4 flex flex-wrap items-center gap-4">
                    <Input
                        className="max-w-xs"
                        placeholder="Filter by name, serial, person, client"
                        value={query}
                        onChange={(event) => setQuery(event.target.value)}
                    />
                    <label className="flex items-center gap-2 text-sm text-muted-foreground">
                        <Checkbox checked={showRetired} onChange={(event) => setShowRetired(event.target.checked)} />
                        Show retired
                    </label>
                </div>
                <Table
                    headers={['Asset', 'Kind', 'Assigned to', 'Warranty']}
                    hideOnPhones={[2, 3]}
                    empty="No assets yet. Import a client's equipment list or add one by hand."
                >
                    {shown.map((asset) => (
                        <tr key={asset.id}>
                            <Cell>
                                <Link href={`/assets/${asset.id}`} className="font-medium text-primary hover:underline">
                                    {asset.name}
                                </Link>
                                <div className="text-xs text-muted-foreground">
                                    {[asset.client?.name, asset.site, makeModel(asset), asset.serial]
                                        .filter(Boolean)
                                        .join(' · ')}
                                </div>
                            </Cell>
                            <Cell>
                                {kindLabels[asset.kind]}
                                {asset.status !== 'in_use' && (
                                    <div className="text-xs text-muted-foreground">{statusLabels[asset.status]}</div>
                                )}
                            </Cell>
                            <Cell>{asset.assigned_to ?? <span className="text-muted-foreground">–</span>}</Cell>
                            <Cell>
                                <WarrantyCell asset={asset} />
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
