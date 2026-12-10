import { Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type AssetRow, kindLabels, makeModel, WarrantyCell } from './shared';

export default function PortalAssets({ assets }: { assets: AssetRow[] }) {
    const groups = new Map<string, AssetRow[]>();
    for (const asset of assets) {
        const key = asset.site ?? 'Other equipment';
        groups.set(key, [...(groups.get(key) ?? []), asset]);
    }

    return (
        <AppLayout title="Equipment">
            <PageHeader
                title="Equipment"
                description="The equipment we look after for you, where it is, who uses it, and when each warranty ends."
            />
            {assets.length === 0 && (
                <Panel>
                    <p className="py-6 text-center text-sm text-muted-foreground">Nothing to show yet.</p>
                </Panel>
            )}
            <div className="space-y-6">
                {[...groups.entries()].map(([site, rows]) => (
                    <Panel key={site} title={site}>
                        <Table headers={['Equipment', 'Assigned to', 'Warranty']} hideOnPhones={[2]} empty="">
                            {rows.map((asset) => (
                                <tr key={asset.id}>
                                    <Cell>
                                        <div className="font-medium">{asset.name}</div>
                                        <div className="text-xs text-muted-foreground">
                                            {[kindLabels[asset.kind], makeModel(asset), asset.serial]
                                                .filter(Boolean)
                                                .join(' · ')}
                                        </div>
                                    </Cell>
                                    <Cell>{asset.assigned_to ?? '–'}</Cell>
                                    <Cell>
                                        <WarrantyCell asset={asset} />
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                ))}
            </div>
        </AppLayout>
    );
}
