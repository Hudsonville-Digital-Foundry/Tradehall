import Markdown from '@/components/Markdown';
import { Badge, Panel } from '@/components/ui';

export type Tone = 'neutral' | 'good' | 'warn' | 'bad';

export interface ReportRow {
    id: number;
    client_id: number;
    client?: { id: number; name: string } | null;
    month: string;
    label: string;
    status: 'draft' | 'sent';
    generated_at: string;
    sent_at: string | null;
    sections: number;
}

export interface Section {
    key: string;
    title: string;
    data: {
        summary?: string;
        stats: { label: string; value: string; detail?: string; tone?: Tone }[];
        rows: { title: string; detail?: string; badge?: string; tone?: Tone }[];
    };
}

export interface ReportDetail extends ReportRow {
    note: string | null;
    note_html: string;
    content: Section[];
}

const toneText: Record<Tone, string> = {
    neutral: 'text-foreground',
    good: 'text-success',
    warn: 'text-warning',
    bad: 'text-destructive',
};

export function StatusBadge({ report }: { report: ReportRow }) {
    return report.status === 'sent' ? <Badge tone="good">Sent</Badge> : <Badge tone="warn">Draft</Badge>;
}

/** The report as the client reads it: the note, then each section. */
export function ReportBody({ report }: { report: ReportDetail }) {
    return (
        <div className="space-y-6">
            {report.note && (
                <Panel>
                    <Markdown html={report.note_html} />
                </Panel>
            )}
            {report.content.map((section) => (
                <Panel key={section.key} title={section.title} description={section.data.summary}>
                    {section.data.stats.length > 0 && (
                        <dl className="grid gap-4 sm:grid-cols-3">
                            {section.data.stats.map((stat) => (
                                <div key={stat.label}>
                                    <dt className="text-xs text-muted-foreground">{stat.label}</dt>
                                    <dd className={`mt-0.5 text-xl font-semibold ${toneText[stat.tone ?? 'neutral']}`}>
                                        {stat.value}
                                    </dd>
                                    {stat.detail && <div className="text-xs text-muted-foreground">{stat.detail}</div>}
                                </div>
                            ))}
                        </dl>
                    )}
                    {section.data.rows.length > 0 && (
                        <ul className="mt-4 divide-y divide-border">
                            {section.data.rows.map((row, i) => (
                                <li key={i} className="flex items-start justify-between gap-4 py-2 text-sm">
                                    <div>
                                        <div className="font-medium text-foreground">{row.title}</div>
                                        {row.detail && (
                                            <div className="text-xs text-muted-foreground">{row.detail}</div>
                                        )}
                                    </div>
                                    {row.badge && <Badge tone={row.tone ?? 'neutral'}>{row.badge}</Badge>}
                                </li>
                            ))}
                        </ul>
                    )}
                </Panel>
            ))}
        </div>
    );
}
