import { Link, router } from '@inertiajs/react';

import { type CustomFieldPanel, CustomFieldsPanel } from '@/components/CustomFields';
import EmailActivityPanel from '@/components/EmailActivity';
import { Button, ButtonLink, PageHeader, Panel } from '@/components/ui';
import Markdown from '@/components/Markdown';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';
import type { EmailActivity } from '@/types';

import SigningRecord from './SigningRecord';
import StatusBadge from './StatusBadge';
import type { Contract } from './types';

interface Props {
    custom_fields: CustomFieldPanel;
    emails: EmailActivity;
    contract: Contract;
    body_html: string;
    sent_by: string;
    intact: boolean;
    can_manage: boolean;
}

export default function ContractShow({
    custom_fields,
    emails,
    contract,
    body_html,
    sent_by,
    intact,
    can_manage,
}: Props) {
    const remove = () => {
        if (confirm(`Delete draft ${contract.number}?`)) {
            router.delete(`/contracts/${contract.id}`);
        }
    };

    return (
        <AppLayout title={contract.title}>
            <PageHeader
                title={contract.title}
                description={
                    <>
                        {contract.number} ·{' '}
                        <Link href={`/clients/${contract.client_id}`} className="text-primary hover:underline">
                            {contract.client?.name}
                        </Link>
                        {contract.sent_at &&
                            ` · Sent ${formatDateTime(contract.sent_at)}${sent_by ? ` by ${sent_by}` : ''}`}
                    </>
                }
                actions={
                    <>
                        {contract.status !== 'draft' && (
                            <a
                                href={`/contracts/${contract.id}/print`}
                                target="_blank"
                                rel="noreferrer"
                                className="inline-flex h-10 items-center rounded-md border border-input bg-card px-4 text-sm font-medium text-foreground hover:bg-accent sm:h-9"
                            >
                                Print or PDF
                            </a>
                        )}
                        {can_manage && contract.status === 'draft' && (
                            <>
                                <Button variant="ghost" onClick={remove}>
                                    Delete
                                </Button>
                                <ButtonLink href={`/contracts/${contract.id}/edit`} variant="outline">
                                    Edit
                                </ButtonLink>
                                <Button onClick={() => router.post(`/contracts/${contract.id}/send`)}>
                                    Send for signature
                                </Button>
                            </>
                        )}
                        {can_manage && contract.status === 'sent' && (
                            <Button variant="outline" onClick={() => router.post(`/contracts/${contract.id}/withdraw`)}>
                                Withdraw
                            </Button>
                        )}
                    </>
                }
            />
            <CustomFieldsPanel panel={custom_fields} className="mb-6" />
            <EmailActivityPanel activity={emails} className="mb-6" />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_20rem]">
                <Panel>
                    <Markdown html={body_html} />
                </Panel>
                <div className="space-y-6">
                    <Panel title="Status" actions={<StatusBadge status={contract.status} />}>
                        <SigningRecord contract={contract} intact={intact} />
                    </Panel>
                </div>
            </div>
        </AppLayout>
    );
}
