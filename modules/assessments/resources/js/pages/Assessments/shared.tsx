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
