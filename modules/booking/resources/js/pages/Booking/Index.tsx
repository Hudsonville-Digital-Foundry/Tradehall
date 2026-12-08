import { Link, router } from '@inertiajs/react';

import { Notice } from '@/components/SettingsParts';
import { Badge, Button, ButtonLink, buttonVariants, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type Appointment, formatDay, formatTime } from './shared';

interface Props {
    appointments: Appointment[];
    past: boolean;
    timezone: string;
    enabled: boolean;
    public_url: string;
    can_manage: boolean;
}

export default function BookingIndex({ appointments, past, timezone, enabled, public_url, can_manage }: Props) {
    const cancel = (appointment: Appointment) => {
        if (confirm(`Cancel ${appointment.name}'s booking? They'll get an email saying so.`)) {
            router.delete(`/appointments/${appointment.id}`, { preserveScroll: true });
        }
    };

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
            <div className="mb-4 flex gap-2" role="tablist" aria-label="When">
                {[
                    { value: false, label: 'Upcoming' },
                    { value: true, label: 'Past' },
                ].map((tab) => (
                    <button
                        key={tab.label}
                        type="button"
                        role="tab"
                        aria-selected={past === tab.value}
                        onClick={() =>
                            router.get('/appointments', tab.value ? { past: true } : {}, { preserveState: true })
                        }
                        className={`rounded-full border px-3 py-1 text-sm ${
                            past === tab.value
                                ? 'border-primary bg-primary text-primary-foreground'
                                : 'border-border bg-card text-foreground hover:bg-accent'
                        }`}
                    >
                        {tab.label}
                    </button>
                ))}
            </div>
            <Panel>
                <Table
                    headers={['When', 'Who', 'Service', 'Status', '']}
                    hideOnPhones={[3]}
                    empty={past ? 'No past bookings.' : 'Nothing booked yet.'}
                >
                    {appointments.map((appointment) => (
                        <tr key={appointment.id}>
                            <Cell>
                                <div className="font-medium text-foreground">
                                    {formatDay(appointment.starts_at, timezone)}
                                </div>
                                <div className="text-xs text-muted-foreground">
                                    {formatTime(appointment.starts_at, timezone)} to{' '}
                                    {formatTime(appointment.ends_at, timezone)}
                                </div>
                            </Cell>
                            <Cell>
                                {appointment.lead_id ? (
                                    <Link
                                        href={`/leads/${appointment.lead_id}`}
                                        className="font-medium text-primary hover:underline"
                                    >
                                        {appointment.company || appointment.name}
                                    </Link>
                                ) : (
                                    <span className="font-medium text-foreground">
                                        {appointment.company || appointment.name}
                                    </span>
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
                            </Cell>
                            <Cell>{appointment.service?.name}</Cell>
                            <Cell>
                                {appointment.status === 'cancelled' ? (
                                    <Badge tone="bad">Cancelled</Badge>
                                ) : (
                                    <Badge tone="good">Booked</Badge>
                                )}
                            </Cell>
                            <Cell className="text-right">
                                {can_manage && !past && appointment.status === 'booked' && (
                                    <Button size="sm" variant="ghost" onClick={() => cancel(appointment)}>
                                        Cancel
                                    </Button>
                                )}
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
