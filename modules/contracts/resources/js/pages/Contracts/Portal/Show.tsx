import { router, useForm, usePage } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';

import { type CustomFieldPanel, PortalCustomFields } from '@/components/CustomFields';
import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import Markdown from '@/components/Markdown';
import AppLayout from '@/layouts/AppLayout';
import type { SharedProps } from '@/types';

import SignatureFields from '../SignatureFields';
import SigningRecord from '../SigningRecord';
import StatusBadge from '../StatusBadge';
import type { Contract } from '../types';

interface Props {
    custom_fields: CustomFieldPanel;
    contract: Contract;
    body_html: string;
    signer: string;
}

export default function PortalContract({ custom_fields, contract, body_html, signer }: Props) {
    const { brand } = usePage<SharedProps>().props;
    const form = useForm({ name: signer, agree: false });
    const [declining, setDeclining] = useState(false);
    const [reason, setReason] = useState('');

    function sign(event: FormEvent) {
        event.preventDefault();
        form.post(`/portal/contracts/${contract.id}/sign`);
    }

    return (
        <AppLayout title={contract.title}>
            <PageHeader
                title={contract.title}
                description={`${contract.number} from ${brand.name}`}
                actions={
                    <a
                        href={`/contracts/${contract.id}/print`}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex h-10 items-center rounded-md border border-input bg-card px-4 text-sm font-medium text-foreground hover:bg-accent sm:h-9"
                    >
                        Print or PDF
                    </a>
                }
            />
            <PortalCustomFields panel={custom_fields} className="mb-6" />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_22rem]">
                <Panel>
                    <Markdown html={body_html} />
                </Panel>
                <div className="space-y-6">
                    {contract.status === 'sent' ? (
                        <Panel title="Sign this contract">
                            {declining ? (
                                <div className="space-y-4">
                                    <Field label="Anything we should change? (optional)">
                                        <textarea
                                            rows={4}
                                            value={reason}
                                            onChange={(e) => setReason(e.target.value)}
                                            className={inputClass}
                                        />
                                    </Field>
                                    <div className="flex justify-end gap-2">
                                        <Button variant="ghost" onClick={() => setDeclining(false)}>
                                            Back
                                        </Button>
                                        <Button
                                            variant="destructive"
                                            onClick={() =>
                                                router.post(`/portal/contracts/${contract.id}/decline`, { reason })
                                            }
                                        >
                                            Decline contract
                                        </Button>
                                    </div>
                                </div>
                            ) : (
                                <form onSubmit={sign} className="space-y-4">
                                    <SignatureFields
                                        name={form.data.name}
                                        agree={form.data.agree}
                                        errors={form.errors}
                                        business={brand.name}
                                        onName={(name) => form.setData('name', name)}
                                        onAgree={(agree) => form.setData('agree', agree)}
                                    />
                                    <div className="flex flex-wrap justify-end gap-2">
                                        <Button variant="ghost" onClick={() => setDeclining(true)}>
                                            Decline
                                        </Button>
                                        <Button type="submit" disabled={form.processing}>
                                            Sign contract
                                        </Button>
                                    </div>
                                </form>
                            )}
                        </Panel>
                    ) : (
                        <Panel title="Status" actions={<StatusBadge status={contract.status} />}>
                            <SigningRecord contract={contract} />
                        </Panel>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}
