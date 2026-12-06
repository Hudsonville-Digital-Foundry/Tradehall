import { Form, Link, router } from '@inertiajs/react';

import { Badge, Button, ButtonLink, Cell, Field, PageHeader, Panel, Table, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime } from '@/lib/format';

import { type Automation, type Run, type Version, codeClass, runTone } from './types';

interface Props {
    automation: Automation;
    trigger_label: string;
    role: string | null;
    role_id: number | null;
    versions: Version[];
    runs: Run[];
    events: { id: number; label: string }[];
    ai: boolean;
}

export default function AutomationShow({
    automation,
    trigger_label,
    role,
    role_id,
    versions,
    runs,
    events,
    ai,
}: Props) {
    const live = automation.version;
    const path = `/automations/${automation.id}`;
    const setStatus = (status: 'active' | 'paused') => router.put(`${path}/status`, { status });

    return (
        <AppLayout title={automation.name}>
            <PageHeader
                title={automation.name}
                description={automation.description ?? undefined}
                actions={
                    <>
                        {automation.status === 'active' ? (
                            <Button variant="outline" onClick={() => setStatus('paused')}>
                                Pause
                            </Button>
                        ) : (
                            <Button onClick={() => setStatus('active')}>Resume</Button>
                        )}
                        <ButtonLink variant="outline" href={`${path}/edit`}>
                            Edit
                        </ButtonLink>
                    </>
                }
            />
            {automation.paused_reason && (
                <p className="mb-6 rounded-lg bg-warning/10 px-4 py-3 text-sm text-foreground">
                    {automation.paused_reason}
                </p>
            )}
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    {live && (
                        <Panel title={`Version ${live.number} is live`}>
                            {live.summary && <p className="mb-3 text-sm text-foreground">{live.summary}</p>}
                            <pre className={`${codeClass} overflow-x-auto`}>{live.code}</pre>
                        </Panel>
                    )}
                    <Panel title="Runs">
                        <Table headers={['Run', 'Version', 'When', 'Status']} hideOnPhones={[2]} empty="No runs yet.">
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
                                    <Cell>{run.version?.number}</Cell>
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
                    <Panel title="Versions">
                        <Table headers={['Version', 'Made by', 'When', '']} hideOnPhones={[3]}>
                            {versions.map((version) => (
                                <tr key={version.id}>
                                    <Cell>
                                        {version.number}
                                        {version.source === 'drafted' && (
                                            <span className="text-muted-foreground"> (drafted)</span>
                                        )}
                                    </Cell>
                                    <Cell>{version.creator?.name ?? 'Unknown'}</Cell>
                                    <Cell>{formatDateTime(version.created_at)}</Cell>
                                    <Cell className="text-right">
                                        {version.id === automation.version_id ? (
                                            <Badge tone="good">Live</Badge>
                                        ) : (
                                            <Button
                                                variant="outline"
                                                onClick={() =>
                                                    router.put(`${path}/live-version`, { version_id: version.id })
                                                }
                                            >
                                                Make live
                                            </Button>
                                        )}
                                    </Cell>
                                </tr>
                            ))}
                        </Table>
                    </Panel>
                </div>
                <div className="space-y-6">
                    <Panel title="Settings">
                        <dl className="space-y-2 text-sm">
                            <Row label="Runs when">{trigger_label}</Row>
                            <Row label="Works as role">{role ?? 'No role'}</Row>
                            <Row label="Allowed domains">
                                {live && live.allowed_domains.length > 0 ? live.allowed_domains.join(', ') : 'None'}
                            </Row>
                            <Row label="Failures in a row">{automation.consecutive_failures}</Row>
                        </dl>
                    </Panel>
                    <Panel title="Test it">
                        <Form action={`${path}/test-runs`} method="post" className="space-y-3">
                            {({ errors, processing }) => (
                                <>
                                    {events.length > 0 ? (
                                        <Field label="Replay on" error={errors.event_id}>
                                            <select name="event_id" className={inputClass}>
                                                {events.map((event) => (
                                                    <option key={event.id} value={event.id}>
                                                        {event.label}
                                                    </option>
                                                ))}
                                            </select>
                                        </Field>
                                    ) : (
                                        <p className="text-sm text-muted-foreground">
                                            Nothing has happened yet, so it replays the event's example.
                                        </p>
                                    )}
                                    <Button type="submit" variant="outline" disabled={processing}>
                                        Test run
                                    </Button>
                                    <p className="text-xs text-muted-foreground">
                                        Nothing is sent or changed. Tools that only read run for real.
                                    </p>
                                </>
                            )}
                        </Form>
                    </Panel>
                    {ai && role_id && (
                        <Panel title="Change it with AI">
                            <Form action="/automation-drafts" method="post" className="space-y-3">
                                {({ errors, processing }) => (
                                    <>
                                        <input type="hidden" name="automation_id" value={automation.id} />
                                        <input type="hidden" name="role_id" value={role_id} />
                                        <Field label="What should change?" error={errors.prompt}>
                                            <textarea name="prompt" rows={3} className={inputClass} />
                                        </Field>
                                        <Button type="submit" variant="outline" disabled={processing}>
                                            Draft a new version
                                        </Button>
                                    </>
                                )}
                            </Form>
                        </Panel>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
    return (
        <div>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd>{children}</dd>
        </div>
    );
}
