import { Link, useForm } from '@inertiajs/react';
import { Eye } from 'lucide-react';
import { type FormEvent, useState } from 'react';

import { type Column, DataTable } from '@/components/DataTable';
import { Badge, Button, Dialog, Field, Panel, Select } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';
import type { ListState } from '@/types';

type Via = 'web' | 'mcp' | 'agent' | 'automation' | 'system';

interface Entry {
    id: number;
    user_id: number | null;
    actor: string;
    via: Via;
    action: string;
    summary: string;
    client_id: number | null;
    client: string | null;
    subject_type: string | null;
    subject_id: number | null;
    tool: string | null;
    details: Record<string, unknown> | null;
    ip: string | null;
    created_at: string;
}

interface Choice {
    days: number;
    label: string;
}

const vias: Record<Via, string> = {
    web: 'Web',
    mcp: 'MCP client',
    agent: 'Agent',
    automation: 'Automation',
    system: 'Automatic',
};

export default function AuditLog({
    entries,
    list,
    keep_days,
    keep_choices,
}: {
    entries: Entry[];
    list: ListState;
    keep_days: number;
    keep_choices: Choice[];
}) {
    const [open, setOpen] = useState<Entry | null>(null);
    const form = useForm({ keep_days });

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put('/settings/audit-log', { preserveScroll: true });
    }

    const columns: Column<Entry>[] = [
        {
            key: 'when',
            header: 'When',
            sort: 'when',
            sortFirst: 'desc',
            hideOnPhones: true,
            className: 'whitespace-nowrap text-muted-foreground',
            cell: (entry) => formatDateTime(entry.created_at),
        },
        {
            key: 'actor',
            header: 'Who',
            sort: 'actor',
            cell: (entry) => (
                <div className="min-w-0">
                    <span className="block truncate font-medium text-foreground">{entry.actor}</span>
                    <span className="block text-xs text-muted-foreground">{vias[entry.via] ?? entry.via}</span>
                    <span className="block text-xs text-muted-foreground sm:hidden">
                        {formatDateTime(entry.created_at)}
                    </span>
                </div>
            ),
        },
        {
            key: 'summary',
            header: 'What',
            cell: (entry) => (
                <div className="min-w-0">
                    <button
                        type="button"
                        onClick={() => setOpen(entry)}
                        className="text-left text-foreground hover:text-primary hover:underline"
                    >
                        {entry.summary}
                    </button>
                    {entry.tool && (
                        <span className="mt-0.5 block font-mono text-xs text-muted-foreground">{entry.tool}</span>
                    )}
                </div>
            ),
        },
        {
            key: 'client',
            header: 'Client',
            hideOnPhones: true,
            cell: (entry) =>
                entry.client_id && entry.client ? (
                    <Link href={`/clients/${entry.client_id}`} className="hover:text-primary hover:underline">
                        {entry.client}
                    </Link>
                ) : null,
        },
        {
            key: 'action',
            header: 'Action',
            hideOnPhones: true,
            cell: (entry) => (
                <Badge variant={entry.action === 'tool.denied' ? 'destructive' : 'secondary'}>{entry.action}</Badge>
            ),
        },
    ];

    return (
        <SettingsLayout
            title="Audit log"
            description="Who changed settings, access, invoices, and contracts, and how: on the web, from an MCP client like Claude, or by an agent or automation. Secrets are never written here."
        >
            <div className="space-y-6">
                <DataTable
                    list={list}
                    rows={entries}
                    columns={columns}
                    rowKey={(entry) => entry.id}
                    empty="Nothing has been logged yet."
                    rowActions={(entry) => [{ label: 'Details', icon: Eye, onSelect: () => setOpen(entry) }]}
                />

                <form onSubmit={submit}>
                    <Panel
                        title="Keep entries"
                        description="Older entries are deleted each night. Changing this is logged too."
                    >
                        <div className="flex flex-wrap items-start gap-3">
                            <Field label="Keep for" error={form.errors.keep_days}>
                                <Select
                                    value={form.data.keep_days}
                                    onChange={(e) => form.setData('keep_days', Number(e.target.value))}
                                    className="min-w-40"
                                >
                                    {keep_choices.map((choice) => (
                                        <option key={choice.days} value={choice.days}>
                                            {choice.label}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                            <Button
                                type="submit"
                                className="field-offset"
                                disabled={form.processing || form.data.keep_days === keep_days}
                            >
                                Save
                            </Button>
                        </div>
                    </Panel>
                </form>
            </div>

            <Dialog open={open !== null} onClose={() => setOpen(null)} title={open?.summary ?? ''}>
                {open && (
                    <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
                        <dt className="text-muted-foreground">When</dt>
                        <dd>{formatDateTime(open.created_at)}</dd>
                        <dt className="text-muted-foreground">Who</dt>
                        <dd>
                            {open.actor} ({vias[open.via] ?? open.via})
                        </dd>
                        <dt className="text-muted-foreground">Action</dt>
                        <dd className="font-mono text-xs">{open.action}</dd>
                        {open.tool && (
                            <>
                                <dt className="text-muted-foreground">Tool</dt>
                                <dd className="font-mono text-xs">{open.tool}</dd>
                            </>
                        )}
                        {open.ip && (
                            <>
                                <dt className="text-muted-foreground">Address</dt>
                                <dd className="font-mono text-xs">{open.ip}</dd>
                            </>
                        )}
                        {open.details && (
                            <>
                                <dt className="text-muted-foreground">Details</dt>
                                <dd>
                                    <pre className="max-h-80 overflow-auto rounded-md bg-muted p-2 text-xs whitespace-pre-wrap">
                                        {JSON.stringify(open.details, null, 2)}
                                    </pre>
                                </dd>
                            </>
                        )}
                    </dl>
                )}
            </Dialog>
        </SettingsLayout>
    );
}
