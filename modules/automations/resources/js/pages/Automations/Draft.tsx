import { Form, Link } from '@inertiajs/react';
import { statusLabel } from '@/lib/format';

import Markdown from '@/components/Markdown';
import { Badge, Button, Field, PageHeader, Panel, inputClass } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { DryRunResult } from './Calls';
import { type Draft, type Version, codeClass } from './types';

interface Props {
    draft: Draft;
    trigger_label: string | null;
    live: Version | null;
    agent_run: {
        id: number;
        status: string;
        output: string | null;
        output_html: string | null;
        error: string | null;
    } | null;
    summary_html: string | null;
    /** What was asked and the owner's notes, rendered from Markdown. */
    prompt_html: string;
    notes_html: string;
    ai: boolean;
}

export default function AutomationDraft({
    draft,
    trigger_label,
    live,
    agent_run,
    summary_html,
    prompt_html,
    notes_html,
    ai,
}: Props) {
    const decision = `/automation-drafts/${draft.id}/decision`;
    const open = draft.status === 'drafting' || draft.status === 'ready';
    const agentDone = agent_run && (agent_run.status === 'completed' || agent_run.status === 'failed');

    return (
        <AppLayout title={draft.name ?? `Draft #${draft.id}`}>
            <PageHeader
                title={draft.name ?? `Draft #${draft.id}`}
                description={
                    draft.automation ? (
                        <>
                            A new version of{' '}
                            <Link className="text-primary hover:underline" href={`/automations/${draft.automation.id}`}>
                                {draft.automation.name}
                            </Link>
                        </>
                    ) : (
                        `Asked for by ${draft.requester?.name ?? 'someone'}, works as ${draft.role?.name ?? 'a role'}`
                    )
                }
                actions={
                    <Badge tone={draft.status === 'ready' ? 'warn' : 'neutral'}>{statusLabel(draft.status)}</Badge>
                }
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="min-w-0 space-y-6 lg:col-span-2">
                    <Panel title="What was asked">
                        <Markdown html={prompt_html} />
                        {notes_html && (
                            <div className="mt-3 text-sm text-muted-foreground">
                                <p className="font-medium">Your notes</p>
                                <Markdown html={notes_html} className="mt-1 text-muted-foreground" />
                            </div>
                        )}
                    </Panel>

                    {draft.status === 'drafting' && (
                        <Panel title="The agent is drafting">
                            {agentDone ? (
                                <div className="space-y-2 text-sm text-foreground">
                                    <p>The agent finished without a draft{agent_run.error && `: ${agent_run.error}`}</p>
                                    {!agent_run.error && agent_run.output_html && (
                                        <Markdown html={agent_run.output_html} />
                                    )}
                                </div>
                            ) : (
                                <p className="text-sm text-muted-foreground">Refresh in a minute to see its draft.</p>
                            )}
                            {agent_run && (
                                <Link
                                    className="mt-2 block text-sm text-primary hover:underline"
                                    href={`/agent-runs/${agent_run.id}`}
                                >
                                    See the agent's work
                                </Link>
                            )}
                        </Panel>
                    )}

                    {summary_html && (
                        <Panel title="What it does">
                            <dl className="space-y-3 text-sm">
                                <div>
                                    <dt className="text-xs text-muted-foreground">Runs when</dt>
                                    <dd>{trigger_label ?? draft.trigger}</dd>
                                </div>
                                <div>
                                    <dt className="text-xs text-muted-foreground">The agent's summary</dt>
                                    <dd>
                                        <Markdown html={summary_html} />
                                    </dd>
                                </div>
                                <div>
                                    <dt className="text-xs text-muted-foreground">Allowed domains</dt>
                                    <dd>
                                        {draft.allowed_domains.length > 0 ? draft.allowed_domains.join(', ') : 'None'}
                                    </dd>
                                </div>
                            </dl>
                        </Panel>
                    )}

                    {draft.dry_run && (
                        <Panel title="Replayed on recent events">
                            <DryRunResult result={draft.dry_run} />
                        </Panel>
                    )}

                    {draft.code && (
                        <Panel title="The script">
                            <pre className={`${codeClass} overflow-x-auto`}>{draft.code}</pre>
                            {live && (
                                <details className="mt-3 text-sm">
                                    <summary className="cursor-pointer text-muted-foreground">
                                        The live version it replaces
                                    </summary>
                                    <pre className={`${codeClass} mt-2 overflow-x-auto`}>{live.code}</pre>
                                </details>
                            )}
                        </Panel>
                    )}
                </div>
                <div className="space-y-6">
                    {open && (
                        <Panel title="Your decision">
                            <div className="space-y-4">
                                {draft.status === 'ready' && (
                                    <Form action={decision} method="post">
                                        {({ processing }) => (
                                            <>
                                                <input type="hidden" name="decision" value="approve" />
                                                <Button type="submit" disabled={processing}>
                                                    Approve and turn on
                                                </Button>
                                            </>
                                        )}
                                    </Form>
                                )}
                                {ai && (
                                    <Form action={decision} method="post" className="space-y-3">
                                        {({ errors, processing }) => (
                                            <>
                                                <input type="hidden" name="decision" value="revise" />
                                                <Field label="Send it back with notes" error={errors.notes}>
                                                    <textarea name="notes" rows={3} className={inputClass} />
                                                </Field>
                                                <Button type="submit" variant="outline" disabled={processing}>
                                                    Ask for changes
                                                </Button>
                                            </>
                                        )}
                                    </Form>
                                )}
                                <Form action={decision} method="post">
                                    {({ processing }) => (
                                        <>
                                            <input type="hidden" name="decision" value="discard" />
                                            <Button type="submit" variant="outline" disabled={processing}>
                                                Discard
                                            </Button>
                                        </>
                                    )}
                                </Form>
                            </div>
                        </Panel>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}
