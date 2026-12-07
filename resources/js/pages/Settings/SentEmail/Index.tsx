import { Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { ButtonLink, Input, Panel, Select } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';
import { formatDateTime } from '@/lib/format';

import { HeldNotice, type Status, StatusBadge } from './shared';

interface Row {
    id: number;
    status: Status;
    to: string;
    subject: string;
    created_at: string;
}

interface Props {
    emails: {
        data: Row[];
        next_page_url: string | null;
        prev_page_url: string | null;
    };
    filters: { search: string; status: string };
    held: boolean;
    keep_days: number;
}

export default function SentEmailIndex({ emails, filters, held, keep_days }: Props) {
    const [search, setSearch] = useState(filters.search);
    const go = (next: { search?: string; status?: string }) => {
        const query = { search, status: filters.status, ...next };
        router.get(
            '/settings/sent-email',
            {
                ...(query.search && { search: query.search }),
                ...(query.status && { status: query.status }),
            },
            { preserveState: true },
        );
    };
    const filtered = filters.search !== '' || filters.status !== '';

    return (
        <SettingsLayout
            title="Sent email"
            description={`Every email Tradehall sent, logged, or couldn't send in the last ${keep_days} days.`}
        >
            {held && <HeldNotice />}
            <div className="mb-4 flex flex-wrap gap-2">
                <form
                    className="min-w-0 flex-1 basis-56"
                    onSubmit={(event) => {
                        event.preventDefault();
                        go({});
                    }}
                >
                    <Input
                        type="search"
                        aria-label="Search by subject or recipient"
                        placeholder="Search by subject or recipient"
                        value={search}
                        onChange={(event) => setSearch(event.target.value)}
                    />
                </form>
                <Select
                    aria-label="Status"
                    className="w-full sm:w-40"
                    value={filters.status}
                    onChange={(event) => go({ status: event.target.value })}
                >
                    <option value="">Any status</option>
                    <option value="sent">Sent</option>
                    <option value="logged">Logged</option>
                    <option value="failed">Failed</option>
                </Select>
            </div>
            <Panel>
                {emails.data.length === 0 ? (
                    <p className="py-6 text-center text-sm text-muted-foreground">
                        {filtered ? 'No emails match.' : 'Nothing sent yet.'}
                    </p>
                ) : (
                    <ul className="-my-2 divide-y divide-border">
                        {emails.data.map((email) => (
                            <li key={email.id}>
                                <Link
                                    href={`/settings/sent-email/${email.id}`}
                                    className="-mx-2 flex items-center justify-between gap-3 rounded-md px-2 py-3 hover:bg-accent"
                                >
                                    <span className="min-w-0">
                                        <span className="block truncate text-sm font-medium text-foreground">
                                            {email.subject || '(no subject)'}
                                        </span>
                                        <span className="block truncate text-sm text-muted-foreground">
                                            To {email.to || 'nobody'}
                                        </span>
                                    </span>
                                    <span className="flex shrink-0 flex-col items-end gap-1 sm:flex-row sm:items-center sm:gap-3">
                                        <span className="text-sm text-muted-foreground">
                                            {formatDateTime(email.created_at)}
                                        </span>
                                        <StatusBadge status={email.status} />
                                    </span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                )}
            </Panel>
            {(emails.prev_page_url || emails.next_page_url) && (
                <div className="mt-4 flex justify-between gap-2">
                    {emails.prev_page_url ? (
                        <ButtonLink variant="outline" href={emails.prev_page_url} preserveState>
                            Newer
                        </ButtonLink>
                    ) : (
                        <span />
                    )}
                    {emails.next_page_url && (
                        <ButtonLink variant="outline" href={emails.next_page_url} preserveState>
                            Older
                        </ButtonLink>
                    )}
                </div>
            )}
        </SettingsLayout>
    );
}
