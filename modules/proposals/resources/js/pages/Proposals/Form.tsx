import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';

import { Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatMoney } from '@/lib/format';
import type { Client } from '@/types';

import type { Contract } from '../../../../../contracts/resources/js/pages/Contracts/types';
import LineEditor, {
    type EditableLine,
    blankLine,
    linesTotal,
} from '../../../../../invoicing/resources/js/pages/Invoicing/LineEditor';
import type { Proposal, ProposalLine } from './types';

interface Props {
    proposal: Proposal | null;
    lines: ProposalLine[];
    clients: Client[];
    contracts: Contract[];
    client_id: number | null;
    expires_on: string;
}

const isBlank = (line: EditableLine) => !line.description.trim() && !line.unit_price.trim();

export default function ProposalForm({ proposal, lines, clients, contracts, client_id, expires_on }: Props) {
    const form = useForm({
        client_id: client_id ? String(client_id) : '',
        title: proposal?.title ?? '',
        body: proposal?.body ?? '',
        expires_on,
        due_days: String(proposal?.due_days ?? 14),
        contract_id: proposal?.contract_id ? String(proposal.contract_id) : '',
        lines: lines.length
            ? lines.map((line) => ({
                  description: line.description,
                  quantity: String(Number(line.quantity)),
                  unit_price: line.unit_price,
              }))
            : [{ ...blankLine }],
        send: false,
    });
    const errors = form.errors as Record<string, string | undefined>;
    const heading = proposal ? `Edit ${proposal.number}` : 'New proposal';
    const clientContracts = contracts.filter((c) => String(c.client_id) === form.data.client_id);
    const total = linesTotal(form.data.lines.filter((line) => !isBlank(line)));

    function submit(send: boolean) {
        return (event?: FormEvent) => {
            event?.preventDefault();
            form.transform((data) => ({
                ...data,
                client_id: Number(data.client_id),
                due_days: Number(data.due_days),
                contract_id: data.contract_id ? Number(data.contract_id) : null,
                lines: data.lines.filter((line) => !isBlank(line)),
                send,
            }));
            if (proposal) {
                form.put(`/proposals/${proposal.id}`);
            } else {
                form.post('/proposals');
            }
        };
    }

    return (
        <AppLayout title={heading}>
            <PageHeader
                title={heading}
                description="The client reads it, signs the contract, and accepts in one step. Accepting issues an invoice for the pricing."
            />
            <form onSubmit={submit(false)} className="space-y-6">
                <Panel>
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-4">
                        <Field label="Client" error={errors.client_id}>
                            <select
                                value={form.data.client_id}
                                onChange={(e) =>
                                    form.setData((d) => ({ ...d, client_id: e.target.value, contract_id: '' }))
                                }
                                className={inputClass}
                            >
                                <option value="">Choose a client</option>
                                {clients.map((client) => (
                                    <option key={client.id} value={client.id}>
                                        {client.name}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <div className="md:col-span-3">
                            <Field label="Title" error={errors.title}>
                                <input
                                    value={form.data.title}
                                    onChange={(e) => form.setData('title', e.target.value)}
                                    className={inputClass}
                                />
                            </Field>
                        </div>
                    </div>
                    <div className="mt-4">
                        <Field
                            label="Proposal"
                            error={errors.body}
                            hint="Markdown: the problem, what you'll do, the timeline. ## for headings, - for lists."
                        >
                            <textarea
                                rows={14}
                                value={form.data.body}
                                onChange={(e) => form.setData('body', e.target.value)}
                                className={`${inputClass} font-mono text-sm`}
                            />
                        </Field>
                    </div>
                </Panel>

                <Panel
                    title="Pricing"
                    description="Optional. Accepting the proposal issues an invoice for these lines."
                >
                    <LineEditor
                        lines={form.data.lines}
                        errors={errors}
                        onChange={(lines) => form.setData('lines', lines)}
                    />
                    <p className="mt-4 text-right text-base font-semibold">Total {formatMoney(total)}</p>
                </Panel>

                <Panel title="Terms">
                    <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
                        <Field
                            label="Contract to sign"
                            error={errors.contract_id}
                            hint={
                                form.data.client_id && clientContracts.length === 0
                                    ? 'No open contracts for this client yet.'
                                    : 'Signed when the client accepts.'
                            }
                        >
                            <select
                                value={form.data.contract_id}
                                onChange={(e) => form.setData('contract_id', e.target.value)}
                                className={inputClass}
                            >
                                <option value="">No contract</option>
                                {clientContracts.map((contract) => (
                                    <option key={contract.id} value={contract.id}>
                                        {contract.number} · {contract.title}
                                        {contract.status === 'signed' ? ' (signed)' : ''}
                                    </option>
                                ))}
                            </select>
                        </Field>
                        <Field label="Valid until" error={errors.expires_on}>
                            <input
                                type="date"
                                value={form.data.expires_on}
                                onChange={(e) => form.setData('expires_on', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                        <Field label="Invoice due after (days)" error={errors.due_days}>
                            <input
                                inputMode="numeric"
                                value={form.data.due_days}
                                onChange={(e) => form.setData('due_days', e.target.value)}
                                className={inputClass}
                            />
                        </Field>
                    </div>
                </Panel>

                <div className="flex justify-end gap-2">
                    <Button type="submit" variant="outline" disabled={form.processing}>
                        Save draft
                    </Button>
                    <Button type="button" onClick={submit(true)} disabled={form.processing}>
                        Send proposal
                    </Button>
                </div>
            </form>
        </AppLayout>
    );
}
