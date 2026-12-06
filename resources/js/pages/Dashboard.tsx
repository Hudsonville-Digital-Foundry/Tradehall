import { Link, usePage } from '@inertiajs/react';

import { Badge, Panel, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDateTime, formatMoney, titleCase } from '@/lib/format';
import type { Activity, SharedProps } from '@/types';

type Tone = 'neutral' | 'attention' | 'good';

interface Stat {
    kind: 'stat';
    label: string;
    value: number | string;
    format: 'number' | 'money' | 'hours';
    detail: string | null;
    href: string | null;
    tone: Tone;
}

interface ListItem {
    title: string;
    detail: string;
    href: string;
    badge: { label: string; tone: Tone } | null;
}

interface List {
    kind: 'list';
    title: string;
    href: string | null;
    empty: string;
    items: ListItem[];
}

type Widget = Stat | List;

interface RecentActivity extends Activity {
    client: { id: number; name: string } | null;
}

interface Props {
    widgets: Widget[];
    clients: number;
    activity: RecentActivity[];
    update: { version: string; name: string } | null;
    backup_problem: string | null;
    update_problem: string;
    can_install: boolean;
}

export default function Dashboard({
    widgets,
    clients,
    activity,
    update,
    backup_problem,
    update_problem,
    can_install,
}: Props) {
    const { auth } = usePage<SharedProps>().props;
    const stats = widgets.filter((widget): widget is Stat => widget.kind === 'stat');
    const lists = widgets.filter((widget): widget is List => widget.kind === 'list');
    const firstName = auth.user?.name.split(' ')[0] ?? '';
    const today = new Date().toLocaleDateString('en-US', {
        weekday: 'long',
        month: 'long',
        day: 'numeric',
    });

    return (
        <AppLayout title="Dashboard">
            <PageHeader
                title={`${greeting()}, ${firstName}`}
                description={clients > 0 ? `${today} · ${clients} clients` : today}
            />

            {backup_problem && (
                <div className="mb-6 flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-4 py-3 text-sm text-foreground">
                    <span>{backup_problem}.</span>
                    <Link href="/settings/backups" className="font-medium underline">
                        Check backups
                    </Link>
                </div>
            )}

            {update_problem && (
                <div className="mb-6 flex flex-wrap items-center justify-between gap-2 rounded-md border border-destructive/30 bg-destructive/10 px-4 py-3 text-sm text-foreground">
                    <span>{update_problem}.</span>
                    <Link href="/settings/updates" className="font-medium underline">
                        See what happened
                    </Link>
                </div>
            )}

            {update && (
                <div className="mb-6 flex flex-wrap items-center justify-between gap-2 rounded-md border border-info/30 bg-info/10 px-4 py-3 text-sm text-foreground">
                    <span>Tradehall {update.version} is available.</span>
                    <Link href="/settings/updates" className="font-medium underline">
                        {can_install ? "See what's new and update" : "See what's new and how to update"}
                    </Link>
                </div>
            )}

            {stats.length > 0 && (
                <div className="mb-6 grid grid-cols-2 gap-3 sm:gap-4 xl:grid-cols-4">
                    {stats.map((stat) => (
                        <StatCard key={stat.label} stat={stat} />
                    ))}
                </div>
            )}

            <div className="grid grid-cols-1 items-start gap-6 xl:grid-cols-3 [&>*]:min-w-0">
                <div className="grid grid-cols-1 gap-6 lg:grid-cols-2 xl:col-span-2 [&>*]:min-w-0">
                    {lists.map((list) => (
                        <ListPanel key={list.title} list={list} />
                    ))}
                </div>
                {activity.length > 0 && (
                    <Panel title="Recent activity">
                        <ol className="space-y-3">
                            {activity.map((entry) => (
                                <ActivityRow key={entry.id} entry={entry} />
                            ))}
                        </ol>
                    </Panel>
                )}
            </div>
        </AppLayout>
    );
}

function StatCard({ stat }: { stat: Stat }) {
    const attention = stat.tone === 'attention';
    const body = (
        <>
            <div className="flex items-center gap-2 text-sm text-muted-foreground">
                {attention && <span className="size-2 rounded-full bg-primary" aria-label="Needs attention" />}
                {stat.label}
            </div>
            <div className="mt-2 text-xl font-semibold text-foreground tabular-nums sm:text-2xl">
                {formatStat(stat)}
            </div>
            {stat.detail && (
                <div className={`mt-1 text-xs ${attention ? 'font-medium text-primary' : 'text-muted-foreground'}`}>
                    {stat.detail}
                </div>
            )}
        </>
    );
    const className = `block min-w-0 rounded-lg border bg-card p-3 sm:p-4 ${attention ? 'border-warning/50' : 'border-border'}`;

    return stat.href ? (
        <Link href={stat.href} className={`${className} transition-colors hover:border-ring`}>
            {body}
        </Link>
    ) : (
        <div className={className}>{body}</div>
    );
}

function ListPanel({ list }: { list: List }) {
    return (
        <Panel
            title={list.title}
            actions={
                list.href && (
                    <Link href={list.href} className="text-xs font-medium text-primary hover:underline">
                        View all
                    </Link>
                )
            }
        >
            {list.items.length === 0 ? (
                <p className="py-4 text-center text-sm text-muted-foreground">{list.empty}</p>
            ) : (
                <ul className="-my-2 divide-y divide-border">
                    {list.items.map((item) => (
                        <li key={item.href + item.title}>
                            <Link href={item.href} className="group flex items-center justify-between gap-3 py-2">
                                <span className="min-w-0">
                                    <span className="block truncate text-sm font-medium group-hover:underline">
                                        {item.title}
                                    </span>
                                    <span className="block truncate text-xs text-muted-foreground">{item.detail}</span>
                                </span>
                                {item.badge && (
                                    <span className="shrink-0 whitespace-nowrap">
                                        <Badge tone={item.badge.tone === 'attention' ? 'warn' : item.badge.tone}>
                                            {item.badge.label}
                                        </Badge>
                                    </span>
                                )}
                            </Link>
                        </li>
                    ))}
                </ul>
            )}
        </Panel>
    );
}

function ActivityRow({ entry }: { entry: RecentActivity }) {
    return (
        <li className="flex gap-3 text-sm">
            <span className="mt-1.5 size-2 shrink-0 rounded-full bg-primary" aria-hidden />
            <div className="min-w-0">
                {entry.url ? (
                    <Link href={entry.url} className="font-medium hover:underline">
                        {entry.description}
                    </Link>
                ) : (
                    <span className="font-medium">{entry.description}</span>
                )}
                <div className="text-xs text-muted-foreground">
                    {entry.client && (
                        <>
                            <Link href={`/clients/${entry.client.id}`} className="hover:underline">
                                {entry.client.name}
                            </Link>
                            {' · '}
                        </>
                    )}
                    {titleCase(entry.module)} · {formatDateTime(entry.created_at)}
                </div>
            </div>
        </li>
    );
}

function formatStat(stat: Stat): string {
    switch (stat.format) {
        case 'money':
            return formatMoney(stat.value);
        case 'hours':
            return `${Number(stat.value).toLocaleString('en-US', { maximumFractionDigits: 2 })} h`;
        default:
            return Number(stat.value).toLocaleString('en-US');
    }
}

function greeting(): string {
    const hour = new Date().getHours();

    if (hour < 12) return 'Good morning';
    if (hour < 17) return 'Good afternoon';

    return 'Good evening';
}
