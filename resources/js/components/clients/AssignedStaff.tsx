import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Badge, Button, Dialog, Panel } from '@/components/ui';

export interface AssignedPerson {
    id: number;
    name: string;
    agent: boolean;
}

export interface ClientStaff {
    assigned: AssignedPerson[];
    choices: AssignedPerson[];
    can_edit: boolean;
}

/** Who on staff looks after the client, for roles limited to their assigned clients. */
export default function AssignedStaff({ clientId, staff }: { clientId: number; staff: ClientStaff }) {
    const [open, setOpen] = useState(false);

    return (
        <Panel
            title="Assigned staff"
            description="Roles limited to assigned clients reach this client, and its sub-brands, through these people."
            actions={
                staff.can_edit && (
                    <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
                        Change
                    </Button>
                )
            }
        >
            {staff.assigned.length === 0 ? (
                <p className="py-4 text-center text-sm text-muted-foreground">Nobody is assigned.</p>
            ) : (
                <ul className="flex flex-wrap gap-2 text-sm">
                    {staff.assigned.map((person) => (
                        <li key={person.id} className="flex items-center gap-1.5 rounded-md border px-2 py-1">
                            {person.name}
                            {person.agent && <Badge variant="outline">Agent</Badge>}
                        </li>
                    ))}
                </ul>
            )}
            {open && <AssignDialog clientId={clientId} staff={staff} onClose={() => setOpen(false)} />}
        </Panel>
    );
}

function AssignDialog({ clientId, staff, onClose }: { clientId: number; staff: ClientStaff; onClose: () => void }) {
    const form = useForm<{ user_ids: number[] }>({ user_ids: staff.assigned.map((person) => person.id) });
    const toggle = (id: number, on: boolean) =>
        form.setData('user_ids', on ? [...form.data.user_ids, id] : form.data.user_ids.filter((each) => each !== id));
    const submit = () => form.put(`/clients/${clientId}/staff`, { preserveScroll: true, onSuccess: onClose });

    return (
        <Dialog
            open
            onClose={onClose}
            title="Assigned staff"
            footer={
                <>
                    <Button variant="ghost" onClick={onClose}>
                        Cancel
                    </Button>
                    <Button disabled={form.processing} onClick={submit}>
                        Save
                    </Button>
                </>
            }
        >
            <div className="grid gap-2">
                {staff.choices.map((person) => (
                    <label key={person.id} className="flex items-center gap-3 text-sm">
                        <input
                            type="checkbox"
                            className="size-4"
                            checked={form.data.user_ids.includes(person.id)}
                            onChange={(event) => toggle(person.id, event.target.checked)}
                        />
                        {person.name}
                        {person.agent && <Badge variant="outline">Agent</Badge>}
                    </label>
                ))}
                {form.errors.user_ids && <p className="text-sm text-destructive">{form.errors.user_ids}</p>}
            </div>
        </Dialog>
    );
}
