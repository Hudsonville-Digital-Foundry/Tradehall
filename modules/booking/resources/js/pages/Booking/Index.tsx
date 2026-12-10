import { Link } from '@inertiajs/react';
import { CalendarX, Mail, Phone, UserRound } from 'lucide-react';

import { type Column, DataTable } from '@/components/DataTable';
import { Notice } from '@/components/SettingsParts';
import { Badge, ButtonLink, buttonVariants, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import type { ListState } from '@/types';

import { type Appointment, formatDay, formatTime } from './shared';

interface Props {
    appointments: Appointment[];
    list: ListState;
    timezone: string;
    enabled: boolean;
    public_url: string;
    can_manage: boolean;
}

export default function BookingIndex({ appointments, list, timezone, enabled, public_url, can_manage }: Props) {
    const past = list.filters.when === 'past';
    const columns: Column<Appointment>[] = [
        {
            key: 'when',
            header: 'When',
            sort: 'when',
            cell: (appointment) => (
                <div>
                    <div className="font-medium text-foreground">{formatDay(appointment.starts_at, timezone)}</div>
                    <div className="text-xs text-muted-foreground">
                        {formatTime(appointment.starts_at, timezone)} to {formatTime(appointment.ends_at, timezone)}
                    </div>
                </div>
            ),
        },
        {
            key: 'who',
            header: 'Who',
            sort: 'who',
            cell: (appointment) => (
                <div>
                    {appointment.lead_id ? (
                        <Link
                            href={`/leads/${appointment.lead_id}`}
                            className="font-medium text-foreground hover:text-primary hover:underline"
                        >
                            {appointment.company || appointment.name}
                        </Link>
                    ) : (
                        <span className="font-medium text-foreground">{appointment.company || appointment.name}</span>
                    )}
                    <div className="text-xs text-muted-foreground">
                        {appointment.company && <>{appointment.name} · </>}
                        <a href={`mailto:${appointment.email}`} className="hover:underline">
                            {appointment.email}
                        </a>
                        {appointment.phone && (
                            <>
                                {' · '}
                                <a href={`tel:${appointment.phone}`} className="hover:underline">
                                    {appointment.phone}
                                </a>
                            </>
                        )}
                    </div>
                    {appointment.notes && (
                        <p className="mt-1 max-w-md text-xs whitespace-pre-line text-muted-foreground">
                            {appointment.notes}
                        </p>
                    )}
                </div>
            ),
        },
        {
            key: 'service',
            header: 'Service',
            hideOnPhones: true,
            cell: (appointment) => appointment.service?.name,
        },
        {
            key: 'status',
            header: 'Status',
            hideOnPhones: true,
            cell: (appointment) =>
                appointment.status === 'cancelled' ? (
                    <Badge tone="bad">Cancelled</Badge>
                ) : (
                    <Badge tone="good">Booked</Badge>
                ),
        },
    ];

    return (
        <AppLayout title="Bookings">
            <PageHeader
                title="Bookings"
                description="Times people booked from your booking page."
                actions={
                    <>
                        {enabled && (
                            <a
                                className={buttonVariants({ variant: 'outline' })}
                                href={public_url}
                                target="_blank"
                                rel="noreferrer"
                            >
                                Open booking page
                            </a>
                        )}
                        {can_manage && (
                            <ButtonLink variant="outline" href="/settings/booking">
                                Booking settings
                            </ButtonLink>
                        )}
                    </>
                }
            />
            {!enabled && (
                <div className="mb-4">
                    <Notice>
                        Your booking page is off.{' '}
                        {can_manage && (
                            <Link href="/settings/booking" className="text-primary hover:underline">
                                Turn it on in Settings
                            </Link>
                        )}
                    </Notice>
                </div>
            )}
            <DataTable
                list={list}
                rows={appointments}
                columns={columns}
                rowKey={(appointment) => appointment.id}
                empty={past ? 'No past bookings.' : 'Nothing booked yet.'}
                rowActions={(appointment) => [
                    appointment.lead_id && {
                        label: 'Go to lead',
                        icon: UserRound,
                        href: `/leads/${appointment.lead_id}`,
                    },
                    {
                        label: 'Email',
                        icon: Mail,
                        onSelect: () => window.open(`mailto:${appointment.email}`),
                    },
                    appointment.phone && {
                        label: 'Call',
                        icon: Phone,
                        onSelect: () => window.open(`tel:${appointment.phone}`),
                    },
                    '-',
                    can_manage &&
                        !past &&
                        appointment.status === 'booked' && {
                            label: 'Cancel booking',
                            icon: CalendarX,
                            method: 'delete',
                            href: `/appointments/${appointment.id}`,
                            destructive: true,
                            confirm: {
                                title: `Cancel ${appointment.name}'s booking?`,
                                description: "They'll get an email saying so.",
                                action: 'Cancel booking',
                            },
                        },
                ]}
            />
        </AppLayout>
    );
}
