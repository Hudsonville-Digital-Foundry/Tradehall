import Markdown from '@/components/Markdown';
import { formatDate } from '@/lib/format';
import { Badge } from '@/components/ui';

export type Risk = 'critical' | 'high' | 'medium' | 'low';
export type Kind = 'check' | 'text' | 'number';
export type Status = 'in_progress' | 'completed';

export const riskOrder: Risk[] = ['critical', 'high', 'medium', 'low'];

export const riskLabels: Record<Risk, string> = {
    critical: 'Critical',
    high: 'High',
    medium: 'Medium',
    low: 'Low',
};

export interface Item {
    key: string;
    prompt: string;
    help: string;
    kind: Kind;
    risk?: Risk;
    insurance?: boolean;
    finding?: string;
    recommendation?: string;
}

export interface Section {
    title: string;
    items: Item[];
}

export interface Answer {
    id: number;
    item_key: string;
    value: string | null;
    note: string | null;
    risk: Risk | null;
    finding: string | null;
}

export interface Finding {
    item_key: string;
    section: string;
    prompt: string;
    risk: Risk;
    insurance: boolean;
    finding: string;
    recommendation: string;
    note: string;
}

export interface Photo {
    id: number;
    item_key: string | null;
    caption: string | null;
    name: string;
}

export interface AssessmentRow {
    id: number;
    name: string;
    company: string;
    lead_id: number | null;
    client_id: number | null;
    performed_on: string;
    status: Status;
    completed_at: string | null;
    answered: number;
    total: number;
    counts: Partial<Record<Risk, number>>;
    by: string | null;
}

export function RiskBadge({ risk }: { risk: Risk }) {
    const tone = risk === 'critical' || risk === 'high' ? 'bad' : risk === 'medium' ? 'warn' : 'neutral';

    return <Badge tone={tone}>{riskLabels[risk]}</Badge>;
}

export function StatusBadge({ status }: { status: Status }) {
    return status === 'completed' ? <Badge tone="good">Finished</Badge> : <Badge tone="warn">Underway</Badge>;
}

/** "2 high, 3 medium", or "No findings". */
export function FindingCounts({ counts }: { counts: Partial<Record<Risk, number>> }) {
    const present = riskOrder.filter((risk) => (counts[risk] ?? 0) > 0);
    if (present.length === 0) {
        return <span className="text-muted-foreground">No findings</span>;
    }

    return (
        <span className="flex flex-wrap gap-1.5">
            {present.map((risk) => (
                <span key={risk} className="inline-flex items-center gap-1">
                    <RiskBadge risk={risk} />
                    <span className="text-xs text-muted-foreground">{counts[risk]}</span>
                </span>
            ))}
        </span>
    );
}

export function ProgressBar({ answered, total }: { answered: number; total: number }) {
    const width = total > 0 ? (answered / total) * 100 : 0;

    return (
        <div className="min-w-28">
            <div className="h-1.5 overflow-hidden rounded-full bg-muted">
                <div className="h-full rounded-full bg-primary" style={{ width: `${width}%` }} />
            </div>
            <div className="mt-1 text-xs text-muted-foreground">
                {answered} of {total} answered
            </div>
        </div>
    );
}

export function photoUrl(assessmentId: number, photo: Photo): string {
    return `/checkups/${assessmentId}/photos/${photo.id}`;
}

export type Readiness = 'ready' | 'gap' | 'unverified' | 'not_needed';

export interface ReportFinding {
    item_key: string;
    section: string;
    risk: Risk;
    insurance: boolean;
    finding: string;
    recommendation: string;
}

export interface Report {
    id: number;
    name: string;
    company: string;
    performed_on: string;
    prepared_by: string | null;
    summary: string | null;
    /** The summary rendered from Markdown. */
    summary_html?: string;
    counts: Partial<Record<Risk, number>>;
    findings: ReportFinding[];
    insurance: { item_key: string; section: string; prompt: string; status: Readiness }[];
    insurance_ready: number;
    insurance_total: number;
}

const readinessLabels: Record<Readiness, string> = {
    ready: 'In place',
    gap: 'Missing',
    unverified: 'To confirm',
    not_needed: 'Not needed',
};

function ReadinessBadge({ status }: { status: Readiness }) {
    const tone = status === 'ready' ? 'good' : status === 'gap' ? 'bad' : status === 'unverified' ? 'warn' : 'neutral';

    return <Badge tone={tone}>{readinessLabels[status]}</Badge>;
}

const riskHeadings: Record<Risk, string> = {
    critical: 'Fix now',
    high: 'Fix soon',
    medium: 'Plan to fix',
    low: 'Worth doing',
};

/** A finished checkup as the client reads it. Prints on plain paper. */
export function ReportView({ report }: { report: Report }) {
    const groups = riskOrder
        .map((risk) => ({ risk, findings: report.findings.filter((finding) => finding.risk === risk) }))
        .filter((group) => group.findings.length > 0);

    return (
        <article className="space-y-8 text-foreground print:text-black">
            <header>
                <h1 className="font-heading text-2xl font-semibold">{report.company}</h1>
                <p className="mt-1 text-sm text-muted-foreground">
                    {report.name} on {formatDate(report.performed_on)}
                    {report.prepared_by && <>, by {report.prepared_by}</>}
                </p>
            </header>

            <section className="grid grid-cols-2 gap-3 sm:grid-cols-5">
                {riskOrder.map((risk) => (
                    <div key={risk} className="rounded-lg border p-3 print:break-inside-avoid">
                        <div className="text-2xl font-semibold">{report.counts[risk] ?? 0}</div>
                        <div className="text-xs text-muted-foreground">{riskLabels[risk]} risk</div>
                    </div>
                ))}
                {report.insurance_total > 0 && (
                    <div className="col-span-2 rounded-lg border p-3 sm:col-span-1 print:break-inside-avoid">
                        <div className="text-2xl font-semibold">
                            {report.insurance_ready}/{report.insurance_total}
                        </div>
                        <div className="text-xs text-muted-foreground">Insurance controls in place</div>
                    </div>
                )}
            </section>

            {report.summary_html && (
                <section>
                    <h2 className="mb-2 text-lg font-semibold">Summary</h2>
                    <Markdown html={report.summary_html} />
                </section>
            )}

            <section>
                <h2 className="mb-2 text-lg font-semibold">What we found</h2>
                {groups.length === 0 && <p className="text-sm text-muted-foreground">Nothing that needs fixing.</p>}
                <div className="space-y-6">
                    {groups.map((group) => (
                        <div key={group.risk}>
                            <h3 className="mb-2 flex items-center gap-2 text-sm font-semibold">
                                <RiskBadge risk={group.risk} /> {riskHeadings[group.risk]}
                            </h3>
                            <ul className="space-y-3">
                                {group.findings.map((finding) => (
                                    <li
                                        key={finding.item_key}
                                        className="rounded-lg border p-3 print:break-inside-avoid"
                                    >
                                        <div className="text-xs text-muted-foreground">
                                            {finding.section}
                                            {finding.insurance && ' · Cyber insurance asks about this'}
                                        </div>
                                        <p className="mt-1 text-sm font-medium">{finding.finding}</p>
                                        {finding.recommendation && (
                                            <p className="mt-1 text-sm text-muted-foreground">
                                                {finding.recommendation}
                                            </p>
                                        )}
                                    </li>
                                ))}
                            </ul>
                        </div>
                    ))}
                </div>
            </section>

            {report.insurance.length > 0 && (
                <section className="print:break-before-page">
                    <h2 className="mb-1 text-lg font-semibold">Cyber insurance readiness</h2>
                    <p className="mb-3 text-sm text-muted-foreground">
                        Insurers ask about these controls on their applications, and can deny a claim when the answers
                        weren't true.
                    </p>
                    <ul className="divide-y rounded-lg border">
                        {report.insurance.map((item) => (
                            <li key={item.item_key} className="flex items-start justify-between gap-3 p-3 text-sm">
                                <span>{item.prompt}</span>
                                <span className="shrink-0">
                                    <ReadinessBadge status={item.status} />
                                </span>
                            </li>
                        ))}
                    </ul>
                </section>
            )}
        </article>
    );
}
