import { Link, router } from '@inertiajs/react';

import Markdown from '@/components/Markdown';
import { Button, ButtonLink, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import { type AssetRow, kindLabels, makeModel, statusLabels, WarrantyCell } from './shared';

interface Props {
    asset: AssetRow & { notes: string | null; notes_html: string; site_address?: string | null };
    can_manage: boolean;
}

function Detail({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-0.5 text-sm break-words text-foreground">{children}</dd>
        </div>
    );
}

const none = <span className="text-muted-foreground">–</span>;

export default function AssetShow({ asset, can_manage }: Props) {
    const remove = () => {
        if (confirm(`Remove ${asset.name}?`)) {
            router.delete(`/assets/${asset.id}`);
        }
    };

    return (
        <AppLayout title={asset.name}>
            <PageHeader
                title={asset.name}
                description={
                    <>
                        <Link href={`/clients/${asset.client_id}/assets`} className="text-primary hover:underline">
                            {asset.client?.name}
                        </Link>
                        {asset.site && ` · ${asset.site}`} · {kindLabels[asset.kind]} · {statusLabels[asset.status]}
                    </>
                }
                actions={
                    can_manage && (
                        <div className="flex gap-2">
                            <Button variant="outline" onClick={remove}>
                                Remove
                            </Button>
                            <ButtonLink href={`/assets/${asset.id}/edit`}>Edit</ButtonLink>
                        </div>
                    )
                }
            />
            <div className="space-y-6">
                <Panel title="Details">
                    <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
                        <Detail label="Make and model">{makeModel(asset) || none}</Detail>
                        <Detail label="Serial">{asset.serial ?? none}</Detail>
                        <Detail label="Assigned to">{asset.assigned_to ?? none}</Detail>
                        <Detail label="Site">
                            {asset.site ?? none}
                            {asset.site_address && (
                                <div className="text-xs whitespace-pre-line text-muted-foreground">
                                    {asset.site_address}
                                </div>
                            )}
                        </Detail>
                        <Detail label="Purchased">{asset.purchased_on ? formatDate(asset.purchased_on) : none}</Detail>
                        <Detail label="Warranty ends">
                            <WarrantyCell asset={asset} />
                        </Detail>
                        <Detail label="IP address">{asset.ip_address ?? none}</Detail>
                        <Detail label="In the portal">{asset.portal_visible ? 'Shown' : 'Hidden'}</Detail>
                    </dl>
                </Panel>
                {asset.notes && (
                    <Panel title="Notes">
                        <Markdown html={asset.notes_html} />
                    </Panel>
                )}
            </div>
        </AppLayout>
    );
}
