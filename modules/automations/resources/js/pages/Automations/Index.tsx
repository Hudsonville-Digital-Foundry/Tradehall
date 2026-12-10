import { Form, Link } from '@inertiajs/react';
import { Eye, Pause, Pencil, Play } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import type { ListState } from '@/types';

import { Badge, Button, ButtonLink, Cell, Field, PageHeader, Panel, Table, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import { type Automation, type Draft, type Run, type Trigger, runTone, triggerLabel } from './types';

interface Props {
    automations: Automation[];
    list: ListState;
    drafts: Draft[];
    runs: Run[];
    roles: { id: number; name: string }[];
    triggers: Trigger[];
    ai: boolean;
}

export default function AutomationsIndex({ automations, list, drafts, runs, roles, triggers, ai }: Props) {
    const columns: Column<Automation>[] = [
        {
            key: 'name',
            header: 'Name',
            sort: 'name',
            cell: (automation) => (
                <Link
                    className="font-medium text-foreground hover:text-primary hover:underline"
                    href={`/automations/${automation.id}`}
                >
                    {automation.name}
                </Link>
            ),
        },
        { key: 'trigger', header: 'Runs on', cell: (automation) => triggerLabel(triggers, automation.trigger) },
        {
            key: 'status',
            header: 'Status',
            hideOnPhones: true,
            cell: (automation) => (
                <Badge tone={automation.status === 'active' ? 'good' : 'warn'}>{automation.status}</Badge>
            ),
        },
    ];

    return (
        <AppLayout title="Automations">
            <PageHeader
                title="Automations"
                description="Rules that run a script when something happens in Tradehall."
                actions={<ButtonLink href="/automations/create">New automation</ButtonLink>}
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <section className="space-y-3">
                        <h2 className="text-base font-semibold text-foreground">Automations</h2>
                        <DataTable
                            list={list}
                            rows={automations}
                            columns={columns}
                            rowKey={(automation) => automation.id}
                            empty="No automations yet."
                            rowActions={(automation) => [
                                { label: 'Open', icon: Eye, href: `/automations/${automation.id}` },
                                { label: 'Edit', icon: Pencil, href: `/automations/${automation.id}/edit` },
                                '-',
                                automation.status === 'active'
                                    ? {
                                          label: 'Pause',
                                          icon: Pause,
                                          method: 'put',
                                          href: `/automations/${automation.id}/status`,
                                          data: { status: 'paused' },
                                      }
                                    : {
                                          label: 'Resume',
                                          icon: Play,
                                          method: 'put',
                                          href: `/automations/${automation.id}/status`,
                                          data: { status: 'active' },
                                          confirm: {
                                              title: `Resume ${automation.name}?`,
                                              description: 'It runs again the next time its event happens.',
                                          },
                                      },
                            ]}
                        />
                    </section>
                    <Panel title="Recent runs">
                        <Table
                            headers={['Run', 'Automation', 'When', 'Status']}
                            hideOnPhones={[3]}
                            empty="No runs yet."
                        >
                            {runs.map((run) => (
                                <tr key={run.id}>
                                    <Cell>
                                        <Link
                                            className="text-primary hover:underline"
                                            href={`/automation-runs/${run.id}`}
                                        >
                                            #{run.id}
                                        </Link>
                                    </Cell>
                                    <Cell>{run.automation?.name}</Cell>
                                    <Cell>{formatDateTime(run.created_at)}</Cell>
                                    <Cell>
                                        <Badge tone={runTone[run.status]}>
                                            {run.dry_run ? `test, ${run.status}` : run.status}
                                        </Badge>
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Describe a rule">
                        <Form action="/automation-drafts" method="post" className="space-y-3">
                            {({ errors, processing }) => (
                                <>
                                    <Field label="What should happen?" error={errors.prompt}>
                                        <textarea
                                            name="prompt"
                                            rows={4}
                                            className={inputClass}
                                            placeholder="When a client signs up, add them to Mailchimp with the tag new-client, and email me if they're on the managed IT plan."
                                        />
                                    </Field>
                                    <Field label="Works as role" error={errors.role_id}>
                                        <select name="role_id" className={inputClass}>
                                            {roles.map((role) => (
                                                <option key={role.id} value={role.id}>
                                                    {role.name}
                                                </option>
                                            ))}
                                        </select>
                                    </Field>
                                    <Button type="submit" disabled={processing || !ai}>
                                        Draft it
                                    </Button>
                                    <p className="text-xs text-muted-foreground">
                                        {ai
                                            ? 'An agent writes the script and tests it on recent events. Nothing goes live until you approve it.'
                                            : 'Connect Claude under Settings > Integrations to have an agent draft automations.'}
                                    </p>
                                </>
                            )}
                        </Form>
                    </Panel>
                    {drafts.length > 0 && (
                        <Panel title="Drafts">
                            <ul className="space-y-2 text-sm">
                                {drafts.map((draft) => (
                                    <li key={draft.id} className="flex items-center justify-between gap-2">
                                        <Link
                                            className="text-primary hover:underline"
                                            href={`/automation-drafts/${draft.id}`}
                                        >
                                            {draft.name ?? `Draft #${draft.id}`}
                                        </Link>
                                        <Badge tone={draft.status === 'ready' ? 'warn' : 'neutral'}>
                                            {draft.status === 'ready' ? 'Review' : 'Drafting'}
                                        </Badge>
                                    </li>
                                ))}
                            </ul>
                        </Panel>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}
