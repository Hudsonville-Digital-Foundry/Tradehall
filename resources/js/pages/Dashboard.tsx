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

interface Manifest {
    id: string;
    name: string;
    version: string;
}

interface Props {
    widgets: Widget[];
    clients: number;
    activity: RecentActivity[];
    modules: Manifest[];
    update: { version: string; name: string } | null;
}

export default function Dashboard({ widgets, clients, activity, modules, update }: Props) {
    const { auth } = usePage<SharedProps>().props;
    const stats = widgets.filter((widget): widget is Stat => widget.kind === 'stat');
    const lists = widgets.filter((widget): widget is List => widget.kind === 'list');
    const firstName = auth.user?.name.split(' ')[0] ?? '';
    const today = new Date().toLocaleDateString('en-US', { weekday: 'long', month: 'long', day: 'numeric' });

    return (
        <AppLayout title="Dashboard">
            <PageHeader
                title={`${greeting()}, ${firstName}`}
                description={clients > 0 ? `${today} · ${clients} clients` : today}
            />

            {update && (
                <div className="mb-6 flex flex-wrap items-center justify-between gap-2 rounded-md border border-sky-200 bg-sky-50 px-4 py-3 text-sm text-sky-900">
                    <span>Tradehall {update.version} is available.</span>
                    <Link href="/settings/updates" className="font-medium underline">
                        See what's new and how to update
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

            <p className="mt-8 text-xs text-stone-400">
                Modules: {modules.map((module) => `${module.name} ${module.version}`).join(' · ')}
            </p>
        </AppLayout>
    );
}

function StatCard({ stat }: { stat: Stat }) {
    const attention = stat.tone === 'attention';
    const body = (
        <>
            <div className="flex items-center gap-2 text-sm text-stone-500">
                {attention && <span className="size-2 rounded-full bg-amber-500" aria-label="Needs attention" />}
                {stat.label}
            </div>
            <div className="mt-2 text-xl font-semibold text-stone-900 tabular-nums sm:text-2xl">{formatStat(stat)}</div>
            {stat.detail && (
                <div className={`mt-1 text-xs ${attention ? 'font-medium text-amber-800' : 'text-stone-500'}`}>
                    {stat.detail}
                </div>
            )}
        </>
    );
    const className = `block min-w-0 rounded-lg border bg-white p-3 sm:p-4 ${attention ? 'border-amber-300' : 'border-stone-200'}`;

    return stat.href ? (
        <Link href={stat.href} className={`${className} transition-colors hover:border-stone-400`}>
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
                    <Link href={list.href} className="text-xs font-medium text-amber-800 hover:underline">
                        View all
                    </Link>
                )
            }
        >
            {list.items.length === 0 ? (
                <p className="py-4 text-center text-sm text-stone-500">{list.empty}</p>
            ) : (
                <ul className="-my-2 divide-y divide-stone-100">
                    {list.items.map((item) => (
                        <li key={item.href + item.title}>
                            <Link href={item.href} className="group flex items-center justify-between gap-3 py-2">
                                <span className="min-w-0">
                                    <span className="block truncate text-sm font-medium group-hover:underline">
                                        {item.title}
                                    </span>
                                    <span className="block truncate text-xs text-stone-500">{item.detail}</span>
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
            <span className="mt-1.5 size-2 shrink-0 rounded-full bg-amber-500" aria-hidden />
            <div className="min-w-0">
                {entry.url ? (
                    <Link href={entry.url} className="font-medium hover:underline">
                        {entry.description}
                    </Link>
                ) : (
                    <span className="font-medium">{entry.description}</span>
                )}
                <div className="text-xs text-stone-500">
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
