import { Link } from '@inertiajs/react';

import { Badge, Panel } from '@/components/ui';

type Tone = 'neutral' | 'good' | 'warn' | 'bad';

export interface WebsitePanel {
    key: string;
    title: string;
    data: {
        stats: { label: string; value: string; detail?: string; tone?: Tone }[] | null;
        rows: { title: string; detail?: string; href?: string; badge?: string; tone?: Tone }[] | null;
        note?: string;
        href?: string;
        link_label?: string;
    };
}

const toneText: Record<Tone, string> = {
    neutral: 'text-foreground',
    good: 'text-success',
    warn: 'text-warning',
    bad: 'text-destructive',
};

function RowTitle({ href, title }: { href?: string; title: string }) {
    if (!href) {
        return <span className="text-foreground">{title}</span>;
    }
    if (href.startsWith('/')) {
        return (
            <Link href={href} className="text-primary hover:underline">
                {title}
            </Link>
        );
    }

    return (
        <a href={href} target="_blank" rel="noreferrer" className="text-primary hover:underline">
            {title}
        </a>
    );
}

/** Sections other modules add to a website, such as traffic or errors. */
export default function WebsitePanels({ panels }: { panels: WebsitePanel[] }) {
    return (
        <>
            {panels.map(({ key, title, data }) => (
                <Panel
                    key={key}
                    title={title}
                    actions={
                        data.href && (
                            <a href={data.href} className="text-sm text-primary hover:underline">
                                {data.link_label ?? 'Open'}
                            </a>
                        )
                    }
                >
                    {data.stats && data.stats.length > 0 && (
                        <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                            {data.stats.map((stat) => (
                                <div key={stat.label}>
                                    <dt className="text-xs text-muted-foreground">{stat.label}</dt>
                                    <dd className={`mt-0.5 text-lg font-semibold ${toneText[stat.tone ?? 'neutral']}`}>
                                        {stat.value}
                                    </dd>
                                    {stat.detail && <dd className="text-xs text-muted-foreground">{stat.detail}</dd>}
                                </div>
                            ))}
                        </dl>
                    )}
                    {data.rows && data.rows.length > 0 && (
                        <ul className="mt-4 divide-y border-t text-sm">
                            {data.rows.map((row, i) => (
                                <li key={i} className="flex items-start justify-between gap-3 py-2">
                                    <div className="min-w-0">
                                        <RowTitle href={row.href} title={row.title} />
                                        {row.detail && (
                                            <div className="text-xs text-muted-foreground">{row.detail}</div>
                                        )}
                                    </div>
                                    {row.badge && <Badge tone={row.tone ?? 'neutral'}>{row.badge}</Badge>}
                                </li>
                            ))}
                        </ul>
                    )}
                    {data.note && <p className="mt-3 text-xs text-muted-foreground">{data.note}</p>}
                </Panel>
            ))}
        </>
    );
}
