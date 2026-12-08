import { Link, router, useForm } from '@inertiajs/react';
import { useRef, useState } from 'react';

import Markdown from '@/components/Markdown';
import { Badge, Button, ButtonLink, Field, Input, PageHeader, Panel, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate, statusLabel } from '@/lib/format';

import {
    type Answer,
    type AssessmentRow,
    type Finding,
    type Item,
    type Photo,
    photoUrl,
    ProgressBar,
    type Risk,
    RiskBadge,
    riskLabels,
    riskOrder,
    type Section,
    StatusBadge,
} from './shared';

interface Props {
    assessment: AssessmentRow;
    summary: string | null;
    /** The summary rendered from Markdown. */
    summary_html: string;
    sections: Section[];
    answers: Record<string, Answer>;
    photos: Photo[];
    findings: Finding[];
    lead: { id: number; company: string; stage_label: string } | null;
    can_manage: boolean;
    can_propose: boolean;
    shared_at: string | null;
    proposal: { id: number; number: string; status: string } | null;
}

const choices = [
    { value: 'yes', label: 'Yes', on: 'border-success bg-success text-success-foreground' },
    { value: 'no', label: 'No', on: 'border-destructive bg-destructive text-destructive-foreground' },
    { value: 'unsure', label: 'Unsure', on: 'border-warning bg-warning text-warning-foreground' },
    { value: 'na', label: 'N/A', on: 'border-primary bg-secondary text-secondary-foreground' },
];

const reload = ['assessment', 'answers', 'findings', 'photos'];

function save(assessmentId: number, key: string, data: Record<string, string | null>) {
    router.put(`/checkups/${assessmentId}/answers/${key}`, data, {
        preserveScroll: true,
        preserveState: true,
        only: reload,
    });
}

function PhotoStrip({ assessmentId, photos, editable }: { assessmentId: number; photos: Photo[]; editable: boolean }) {
    if (photos.length === 0) {
        return null;
    }

    return (
        <div className="mt-3 flex flex-wrap gap-2">
            {photos.map((photo) => (
                <figure key={photo.id} className="relative">
                    <a href={photoUrl(assessmentId, photo)} target="_blank" rel="noreferrer">
                        <img
                            src={photoUrl(assessmentId, photo)}
                            alt={photo.caption ?? photo.name}
                            className="size-20 rounded-md border object-cover"
                            loading="lazy"
                        />
                    </a>
                    {editable && (
                        <button
                            type="button"
                            aria-label="Remove photo"
                            className="absolute -top-2 -right-2 flex size-6 items-center justify-center rounded-full border bg-card text-xs text-muted-foreground shadow-sm hover:text-destructive"
                            onClick={() =>
                                router.delete(`/checkups/${assessmentId}/photos/${photo.id}`, {
                                    preserveScroll: true,
                                    only: reload,
                                })
                            }
                        >
                            ×
                        </button>
                    )}
                </figure>
            ))}
        </div>
    );
}

function AddPhoto({ assessmentId, itemKey }: { assessmentId: number; itemKey?: string }) {
    const input = useRef<HTMLInputElement>(null);
    const [uploading, setUploading] = useState(false);
    const [error, setError] = useState<string | null>(null);

    return (
        <>
            <Button type="button" size="sm" variant="ghost" disabled={uploading} onClick={() => input.current?.click()}>
                {uploading ? 'Adding photo' : 'Add photo'}
            </Button>
            <input
                ref={input}
                type="file"
                accept="image/*"
                capture="environment"
                className="hidden"
                onChange={(event) => {
                    const file = event.target.files?.[0];
                    event.target.value = '';
                    if (!file) {
                        return;
                    }
                    setUploading(true);
                    setError(null);
                    router.post(
                        `/checkups/${assessmentId}/photos`,
                        { photo: file, item_key: itemKey ?? '' },
                        {
                            forceFormData: true,
                            preserveScroll: true,
                            preserveState: true,
                            only: reload,
                            onError: (errors) =>
                                setError(errors.photo ?? errors.item_key ?? 'The photo was not added.'),
                            onFinish: () => setUploading(false),
                        },
                    );
                }}
            />
            {error && <p className="w-full text-xs text-destructive">{error}</p>}
        </>
    );
}

function ItemCard({
    assessmentId,
    item,
    answer,
    photos,
    editable,
}: {
    assessmentId: number;
    item: Item;
    answer?: Answer;
    photos: Photo[];
    editable: boolean;
}) {
    const [showHelp, setShowHelp] = useState(false);
    const [noteOpen, setNoteOpen] = useState(Boolean(answer?.note));
    const [findingOpen, setFindingOpen] = useState(false);
    const [note, setNote] = useState(answer?.note ?? '');
    const [value, setValue] = useState(answer?.value ?? '');
    const [finding, setFinding] = useState(answer?.finding ?? '');
    const failing = item.kind === 'check' && (answer?.value === 'no' || answer?.value === 'unsure');

    return (
        <div id={`item-${item.key}`} className="py-4 first:pt-0 last:pb-0">
            <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                    <p className="font-medium text-foreground">{item.prompt}</p>
                    {item.insurance && (
                        <Badge tone="neutral" className="mt-1">
                            Insurance
                        </Badge>
                    )}
                </div>
                {item.help && (
                    <button
                        type="button"
                        className="shrink-0 text-xs text-primary hover:underline"
                        onClick={() => setShowHelp(!showHelp)}
                        aria-expanded={showHelp}
                    >
                        {showHelp ? 'Hide tip' : 'Tip'}
                    </button>
                )}
            </div>
            {showHelp && <p className="mt-1 text-sm text-muted-foreground">{item.help}</p>}

            {item.kind === 'check' ? (
                <div className="mt-3 grid grid-cols-4 gap-2" role="radiogroup" aria-label={item.prompt}>
                    {choices.map((choice) => {
                        const selected = answer?.value === choice.value;

                        return (
                            <button
                                key={choice.value}
                                type="button"
                                role="radio"
                                aria-checked={selected}
                                disabled={!editable}
                                onClick={() => save(assessmentId, item.key, { value: selected ? '' : choice.value })}
                                className={`min-h-11 rounded-md border text-sm font-medium transition-colors disabled:opacity-60 ${
                                    selected ? choice.on : 'border-border bg-card text-foreground hover:bg-accent'
                                }`}
                            >
                                {choice.label}
                            </button>
                        );
                    })}
                </div>
            ) : (
                <div className="mt-3">
                    {item.kind === 'number' ? (
                        <Input
                            inputMode="decimal"
                            className="w-40 text-base"
                            value={value}
                            disabled={!editable}
                            aria-label={item.prompt}
                            onChange={(event) => setValue(event.target.value)}
                            onBlur={() => value !== (answer?.value ?? '') && save(assessmentId, item.key, { value })}
                        />
                    ) : (
                        <Textarea
                            rows={2}
                            className="text-base"
                            value={value}
                            disabled={!editable}
                            aria-label={item.prompt}
                            onChange={(event) => setValue(event.target.value)}
                            onBlur={() => value !== (answer?.value ?? '') && save(assessmentId, item.key, { value })}
                        />
                    )}
                </div>
            )}

            {failing && answer && (
                <div className="mt-3 rounded-md border border-dashed p-3">
                    <div className="flex flex-wrap items-center gap-2">
                        <span className="text-xs text-muted-foreground">Risk</span>
                        {riskOrder.map((risk) => (
                            <button
                                key={risk}
                                type="button"
                                disabled={!editable}
                                aria-pressed={answer.risk === risk}
                                onClick={() => save(assessmentId, item.key, { risk })}
                                className={`min-h-9 rounded-full border px-3 text-xs disabled:opacity-60 ${
                                    answer.risk === risk
                                        ? 'border-primary bg-primary text-primary-foreground'
                                        : 'border-border bg-card text-foreground hover:bg-accent'
                                }`}
                            >
                                {riskLabels[risk]}
                            </button>
                        ))}
                    </div>
                    <p className="mt-2 text-sm text-foreground">{answer.finding ?? item.finding}</p>
                    {item.recommendation && <p className="mt-1 text-sm text-muted-foreground">{item.recommendation}</p>}
                    {editable &&
                        (findingOpen ? (
                            <Field label="Finding for this client" hint="Leave it empty to use the checklist's words.">
                                <Textarea
                                    rows={2}
                                    className="text-base"
                                    value={finding}
                                    placeholder={item.finding}
                                    onChange={(event) => setFinding(event.target.value)}
                                    onBlur={() => save(assessmentId, item.key, { finding })}
                                />
                            </Field>
                        ) : (
                            <button
                                type="button"
                                className="mt-2 text-xs text-primary hover:underline"
                                onClick={() => setFindingOpen(true)}
                            >
                                Reword the finding
                            </button>
                        ))}
                </div>
            )}

            {noteOpen ? (
                <Textarea
                    rows={2}
                    className="mt-3 text-base"
                    placeholder="What you saw. Only staff see notes."
                    value={note}
                    disabled={!editable}
                    aria-label={`Note on ${item.prompt}`}
                    onChange={(event) => setNote(event.target.value)}
                    onBlur={() => note !== (answer?.note ?? '') && save(assessmentId, item.key, { note })}
                />
            ) : null}
            <PhotoStrip assessmentId={assessmentId} photos={photos} editable={editable} />
            {editable && (
                <div className="mt-2 flex flex-wrap items-center gap-1">
                    {!noteOpen && (
                        <Button type="button" size="sm" variant="ghost" onClick={() => setNoteOpen(true)}>
                            Add note
                        </Button>
                    )}
                    <AddPhoto assessmentId={assessmentId} itemKey={item.key} />
                </div>
            )}
        </div>
    );
}

function Findings({ findings }: { findings: Finding[] }) {
    if (findings.length === 0) {
        return <p className="text-sm text-muted-foreground">No findings yet. Every no or unsure answer shows here.</p>;
    }

    return (
        <ul className="divide-y">
            {findings.map((finding) => (
                <li key={finding.item_key} className="py-3 first:pt-0 last:pb-0">
                    <a href={`#item-${finding.item_key}`} className="block">
                        <div className="flex flex-wrap items-center gap-2">
                            <RiskBadge risk={finding.risk} />
                            <span className="text-xs text-muted-foreground">{finding.section}</span>
                            {finding.insurance && <Badge tone="neutral">Insurance</Badge>}
                        </div>
                        <p className="mt-1 text-sm text-foreground">{finding.finding || finding.prompt}</p>
                    </a>
                </li>
            ))}
        </ul>
    );
}

export default function AssessmentShow({
    assessment,
    summary,
    summary_html,
    sections,
    answers,
    photos,
    findings,
    lead,
    can_manage,
    can_propose,
    shared_at,
    proposal,
}: Props) {
    const editable = can_manage && assessment.status === 'in_progress';
    const finish = useForm({ summary: summary ?? '' });
    const [deleting, setDeleting] = useState(false);
    const general = photos.filter((photo) => !photo.item_key);
    const counts = riskOrder
        .map((risk) => [risk, findings.filter((finding) => finding.risk === risk).length] as [Risk, number])
        .filter(([, n]) => n > 0);

    return (
        <AppLayout title={`${assessment.company}: ${assessment.name}`}>
            <PageHeader
                title={assessment.company}
                description={
                    <span className="flex flex-wrap items-center gap-2">
                        {assessment.name} on {formatDate(assessment.performed_on)}
                        <StatusBadge status={assessment.status} />
                        {lead && (
                            <Link href={`/leads/${lead.id}`} className="text-primary hover:underline">
                                Lead: {lead.stage_label}
                            </Link>
                        )}
                        {assessment.client_id && (
                            <Link href={`/clients/${assessment.client_id}`} className="text-primary hover:underline">
                                Client
                            </Link>
                        )}
                    </span>
                }
                actions={
                    can_manage &&
                    (deleting ? (
                        <>
                            <Button variant="destructive" onClick={() => router.delete(`/checkups/${assessment.id}`)}>
                                Delete with its photos
                            </Button>
                            <Button variant="ghost" onClick={() => setDeleting(false)}>
                                Keep it
                            </Button>
                        </>
                    ) : (
                        <Button variant="ghost" onClick={() => setDeleting(true)}>
                            Delete
                        </Button>
                    ))
                }
            />

            <div className="sticky top-0 z-10 -mx-4 mb-4 border-b bg-background/95 px-4 py-2 backdrop-blur sm:mx-0 sm:rounded-md sm:border">
                <div className="flex items-center gap-3">
                    <div className="flex-1">
                        <ProgressBar answered={assessment.answered} total={assessment.total} />
                    </div>
                    <select
                        aria-label="Jump to section"
                        className="h-11 max-w-44 rounded-md border bg-card px-2 text-base sm:text-sm"
                        value=""
                        onChange={(event) =>
                            document.getElementById(event.target.value)?.scrollIntoView({ behavior: 'smooth' })
                        }
                    >
                        <option value="">Jump to</option>
                        {sections.map((section, i) => (
                            <option key={section.title} value={`section-${i}`}>
                                {section.title}
                            </option>
                        ))}
                        <option value="findings">Findings</option>
                    </select>
                </div>
            </div>

            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    {sections.map((section, i) => {
                        const answered = section.items.filter((item) => answers[item.key]?.value).length;

                        return (
                            <div key={section.title} id={`section-${i}`} className="scroll-mt-20">
                                <Panel title={section.title} description={`${answered} of ${section.items.length}`}>
                                    <div className="divide-y">
                                        {section.items.map((item) => (
                                            <ItemCard
                                                key={item.key}
                                                assessmentId={assessment.id}
                                                item={item}
                                                answer={answers[item.key]}
                                                photos={photos.filter((photo) => photo.item_key === item.key)}
                                                editable={editable}
                                            />
                                        ))}
                                    </div>
                                </Panel>
                            </div>
                        );
                    })}
                </div>

                <div className="space-y-6">
                    <div id="findings" className="scroll-mt-20">
                        <Panel
                            title="Findings"
                            description={
                                counts.length > 0
                                    ? counts.map(([risk, n]) => `${n} ${riskLabels[risk].toLowerCase()}`).join(', ')
                                    : undefined
                            }
                        >
                            <Findings findings={findings} />
                        </Panel>
                    </div>
                    <Panel title="Photos" description="Of the site as a whole, such as the network closet.">
                        {general.length === 0 && <p className="text-sm text-muted-foreground">None yet.</p>}
                        <PhotoStrip assessmentId={assessment.id} photos={general} editable={editable} />
                        {editable && (
                            <div className="mt-2 flex flex-wrap items-center gap-1">
                                <AddPhoto assessmentId={assessment.id} />
                            </div>
                        )}
                    </Panel>
                    {assessment.status === 'completed' && (
                        <Panel title="Report and proposal">
                            <div className="space-y-3">
                                <ButtonLink
                                    variant="outline"
                                    className="w-full"
                                    href={`/checkups/${assessment.id}/report`}
                                >
                                    View the report
                                </ButtonLink>
                                {can_manage &&
                                    (shared_at ? (
                                        <div className="text-sm text-muted-foreground">
                                            In the client's portal since {formatDate(shared_at)}.{' '}
                                            <button
                                                type="button"
                                                className="text-primary hover:underline"
                                                onClick={() => router.delete(`/checkups/${assessment.id}/sharing`)}
                                            >
                                                Take it down
                                            </button>
                                        </div>
                                    ) : assessment.client_id ? (
                                        <Button
                                            variant="outline"
                                            className="w-full"
                                            onClick={() => router.post(`/checkups/${assessment.id}/sharing`)}
                                        >
                                            Share in the client's portal
                                        </Button>
                                    ) : (
                                        <p className="text-xs text-muted-foreground">
                                            A lead has no portal yet. Print the report and send it, or write the
                                            proposal.
                                        </p>
                                    ))}
                                {proposal && (
                                    <p className="text-sm">
                                        <Link
                                            href={`/proposals/${proposal.id}`}
                                            className="text-primary hover:underline"
                                        >
                                            Proposal {proposal.number}
                                        </Link>{' '}
                                        <span className="text-muted-foreground">({statusLabel(proposal.status)})</span>
                                    </p>
                                )}
                                {can_propose && (
                                    <ButtonLink className="w-full" href={`/checkups/${assessment.id}/proposal/create`}>
                                        {proposal ? 'Write a new proposal' : 'Write the proposal'}
                                    </ButtonLink>
                                )}
                            </div>
                        </Panel>
                    )}
                    {assessment.status === 'completed' ? (
                        <Panel title="Summary">
                            {summary_html ? (
                                <Markdown html={summary_html} />
                            ) : (
                                <p className="text-sm text-muted-foreground">No summary written.</p>
                            )}
                            {can_manage && (
                                <Button
                                    className="mt-4"
                                    variant="outline"
                                    onClick={() => router.delete(`/checkups/${assessment.id}/completion`)}
                                >
                                    Reopen to change answers
                                </Button>
                            )}
                        </Panel>
                    ) : (
                        can_manage && (
                            <Panel title="Finish">
                                <form
                                    className="space-y-3"
                                    onSubmit={(event) => {
                                        event.preventDefault();
                                        finish.post(`/checkups/${assessment.id}/completion`);
                                    }}
                                >
                                    <Field
                                        label="Summary"
                                        error={finish.errors.summary}
                                        hint="The overall picture in a few sentences, for the report."
                                    >
                                        <Textarea
                                            rows={4}
                                            className="text-base"
                                            value={finish.data.summary}
                                            onChange={(event) => finish.setData('summary', event.target.value)}
                                        />
                                    </Field>
                                    {assessment.answered < assessment.total && (
                                        <p className="text-xs text-muted-foreground">
                                            {assessment.total - assessment.answered} questions are unanswered. You can
                                            still finish.
                                        </p>
                                    )}
                                    <Button type="submit" className="w-full" disabled={finish.processing}>
                                        Finish checkup
                                    </Button>
                                </form>
                            </Panel>
                        )
                    )}
                </div>
            </div>
        </AppLayout>
    );
}
