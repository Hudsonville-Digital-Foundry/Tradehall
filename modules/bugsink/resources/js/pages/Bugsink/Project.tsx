import { Link, router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, PageHeader, Panel, Select } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Props {
    website: { id: number; name: string; url: string; client?: { id: number; name: string } | null };
    connected: boolean;
    can_manage: boolean;
    project: { project_id: number; name: string; dashboard_url: string; dsn: string | null } | null;
    projects: { id: number; label: string }[];
    suggested: number | null;
    error: string | null;
}

function CopyText({ text, label }: { text: string; label: string }) {
    const [copied, setCopied] = useState(false);
    const copy = () => {
        void navigator.clipboard.writeText(text).then(() => {
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
        });
    };

    return (
        <div>
            <pre className="overflow-x-auto rounded-md bg-muted px-3 py-2 text-xs break-all whitespace-pre-wrap text-foreground">
                {text}
            </pre>
            <Button variant="outline" size="sm" className="mt-2" onClick={copy}>
                {copied ? 'Copied' : label}
            </Button>
        </div>
    );
}

export default function BugsinkProject({ website, connected, can_manage, project, projects, suggested, error }: Props) {
    const errors = usePage().props.errors as Record<string, string | undefined>;
    const [picked, setPicked] = useState(String(project?.project_id ?? suggested ?? projects[0]?.id ?? ''));
    const [busy, setBusy] = useState(false);
    const url = `/websites/${website.id}/bugsink`;
    const options = { preserveScroll: true, onStart: () => setBusy(true), onFinish: () => setBusy(false) };

    const link = () => router.put(url, { project_id: Number(picked) }, options);
    const create = () => router.post(url, {}, options);
    const unlink = () => {
        if (confirm(`Stop showing Bugsink errors for ${website.name}? The project and its errors stay in Bugsink.`)) {
            router.delete(url, options);
        }
    };

    return (
        <AppLayout title={`${website.name}: Bugsink`}>
            <PageHeader
                title="Bugsink"
                description={
                    <>
                        <Link href={`/websites/${website.id}`} className="text-primary hover:underline">
                            {website.name}
                        </Link>
                        {website.client && <> · {website.client.name}</>}
                    </>
                }
                actions={
                    project && (
                        <a
                            href={project.dashboard_url}
                            target="_blank"
                            rel="noreferrer"
                            className="text-sm text-primary hover:underline"
                        >
                            Open in Bugsink
                        </a>
                    )
                }
            />
            <div className="max-w-2xl space-y-6">
                {!connected && (
                    <Panel>
                        <p className="text-sm text-muted-foreground">
                            Bugsink isn't connected. Connect it under{' '}
                            <Link href="/settings/integrations" className="text-primary hover:underline">
                                Settings &gt; Integrations
                            </Link>
                            .
                        </p>
                    </Panel>
                )}
                {error && <p className="text-sm text-destructive">Bugsink couldn't be reached: {error}</p>}
                {connected && project && (
                    <Panel
                        title="DSN"
                        description="Give this to the site's Sentry SDK, such as SENTRY_DSN, so its errors land in Bugsink."
                    >
                        <p className="mb-3 text-sm text-foreground">
                            Linked to <strong>{project.name}</strong>.
                        </p>
                        {project.dsn ? (
                            <CopyText text={project.dsn} label="Copy DSN" />
                        ) : (
                            <p className="text-sm text-muted-foreground">Bugsink didn't return the DSN.</p>
                        )}
                    </Panel>
                )}
                {connected && can_manage && (
                    <Panel
                        title={project ? 'Change the link' : 'Link to Bugsink'}
                        description="Pick the Bugsink project this website's errors go to, or create one for it."
                    >
                        {projects.length > 0 && (
                            <div className="flex flex-wrap items-start gap-3">
                                <div className="min-w-64 flex-1">
                                    <Field label="Bugsink project" error={errors.project_id}>
                                        <Select value={picked} onChange={(e) => setPicked(e.target.value)}>
                                            {projects.map((option) => (
                                                <option key={option.id} value={String(option.id)}>
                                                    {option.label}
                                                    {option.id === suggested ? ' (same name)' : ''}
                                                </option>
                                            ))}
                                        </Select>
                                    </Field>
                                </div>
                                <Button
                                    className="field-offset"
                                    onClick={link}
                                    disabled={busy || picked === '' || picked === String(project?.project_id)}
                                >
                                    Link
                                </Button>
                            </div>
                        )}
                        {projects.length === 0 && errors.project_id && (
                            <p className="text-sm text-destructive">{errors.project_id}</p>
                        )}
                        <div className="mt-4 flex flex-wrap gap-3 border-t pt-4">
                            {!project && (
                                <Button variant="outline" onClick={create} disabled={busy}>
                                    Create a project in Bugsink
                                </Button>
                            )}
                            {project && (
                                <Button variant="ghost" onClick={unlink} disabled={busy}>
                                    Unlink
                                </Button>
                            )}
                        </div>
                    </Panel>
                )}
            </div>
        </AppLayout>
    );
}
