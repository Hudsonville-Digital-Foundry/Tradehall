import { Link, router, usePage } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, PageHeader, Panel, Select } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Props {
    website: { id: number; name: string; url: string; client?: { id: number; name: string } | null };
    connected: boolean;
    can_manage: boolean;
    site: { umami_id: string; name: string; domain: string | null; dashboard_url: string; snippet: string } | null;
    sites: { id: string; label: string }[];
    suggested: string | null;
    error: string | null;
}

function Snippet({ code }: { code: string }) {
    const [copied, setCopied] = useState(false);
    const copy = () => {
        void navigator.clipboard.writeText(code).then(() => {
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
        });
    };

    return (
        <div>
            <pre className="overflow-x-auto rounded-md bg-muted px-3 py-2 text-xs break-all whitespace-pre-wrap text-foreground">
                {code}
            </pre>
            <Button variant="outline" size="sm" className="mt-2" onClick={copy}>
                {copied ? 'Copied' : 'Copy tag'}
            </Button>
        </div>
    );
}

export default function UmamiSite({ website, connected, can_manage, site, sites, suggested, error }: Props) {
    const errors = usePage().props.errors as Record<string, string | undefined>;
    const [picked, setPicked] = useState(site?.umami_id ?? suggested ?? sites[0]?.id ?? '');
    const [busy, setBusy] = useState(false);
    const url = `/websites/${website.id}/umami`;
    const options = { preserveScroll: true, onStart: () => setBusy(true), onFinish: () => setBusy(false) };

    const link = () => router.put(url, { umami_website_id: picked }, options);
    const create = () => router.post(url, {}, options);
    const unlink = () => {
        if (confirm(`Stop showing Umami traffic for ${website.name}? The site and its data stay in Umami.`)) {
            router.delete(url, options);
        }
    };

    return (
        <AppLayout title={`${website.name}: Umami`}>
            <PageHeader
                title="Umami"
                description={
                    <>
                        <Link href={`/websites/${website.id}`} className="text-primary hover:underline">
                            {website.name}
                        </Link>
                        {website.client && <> · {website.client.name}</>}
                    </>
                }
                actions={
                    site && (
                        <a
                            href={site.dashboard_url}
                            target="_blank"
                            rel="noreferrer"
                            className="text-sm text-primary hover:underline"
                        >
                            Open in Umami
                        </a>
                    )
                }
            />
            <div className="max-w-2xl space-y-6">
                {!connected && (
                    <Panel>
                        <p className="text-sm text-muted-foreground">
                            Umami isn't connected. Connect it under{' '}
                            <Link href="/settings/integrations" className="text-primary hover:underline">
                                Settings &gt; Integrations
                            </Link>
                            .
                        </p>
                    </Panel>
                )}
                {connected && site && (
                    <Panel title="Tracking tag" description="Put this in the <head> of every page on the site, once.">
                        <p className="mb-3 text-sm text-foreground">
                            Linked to <strong>{site.name}</strong>
                            {site.domain && <> ({site.domain})</>}.
                        </p>
                        <Snippet code={site.snippet} />
                    </Panel>
                )}
                {connected && can_manage && (
                    <Panel
                        title={site ? 'Change the link' : 'Link to Umami'}
                        description="Pick the Umami site that tracks this website, or create one for it."
                    >
                        {error && <p className="mb-3 text-sm text-destructive">Umami couldn't be reached: {error}</p>}
                        <div className="flex flex-wrap items-start gap-3">
                            {sites.length > 0 && (
                                <>
                                    <div className="min-w-64 flex-1">
                                        <Field label="Umami site" error={errors.umami_website_id}>
                                            <Select value={picked} onChange={(e) => setPicked(e.target.value)}>
                                                {sites.map((option) => (
                                                    <option key={option.id} value={option.id}>
                                                        {option.label}
                                                        {option.id === suggested ? ' (same domain)' : ''}
                                                    </option>
                                                ))}
                                            </Select>
                                        </Field>
                                    </div>
                                    <Button
                                        className="field-offset"
                                        onClick={link}
                                        disabled={busy || picked === '' || picked === site?.umami_id}
                                    >
                                        Link
                                    </Button>
                                </>
                            )}
                        </div>
                        {sites.length === 0 && errors.umami_website_id && (
                            <p className="text-sm text-destructive">{errors.umami_website_id}</p>
                        )}
                        <div className="mt-4 flex flex-wrap gap-3 border-t pt-4">
                            {!site && (
                                <Button variant="outline" onClick={create} disabled={busy}>
                                    Create a site in Umami
                                </Button>
                            )}
                            {site && (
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
