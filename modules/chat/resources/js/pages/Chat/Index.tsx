import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Button, Field, Input, PageHeader, Panel, Select, Textarea } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

import { type Person, PeoplePicker, type ThreadSummary, ThreadList } from './parts';

interface Props {
    threads: ThreadSummary[];
    staff: Person[];
    agents: Person[];
}

export default function ChatIndex({ threads, staff, agents }: Props) {
    const [starting, setStarting] = useState(threads.length === 0);

    return (
        <AppLayout title="Chat">
            <PageHeader
                title="Chat"
                description="Work things through with your team and your agents."
                actions={
                    !starting && (
                        <Button onClick={() => setStarting(true)} className="lg:hidden">
                            New chat
                        </Button>
                    )
                }
            />
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                <Panel title="Your chats" className="overflow-hidden [&>div]:p-0">
                    <ThreadList threads={threads} />
                </Panel>
                <div className={starting ? 'block' : 'hidden lg:block'}>
                    <NewChat staff={staff} agents={agents} onCancel={() => setStarting(false)} />
                </div>
            </div>
        </AppLayout>
    );
}

function NewChat({ staff, agents, onCancel }: { staff: Person[]; agents: Person[]; onCancel: () => void }) {
    const form = useForm({ title: '', agent_id: 0, user_ids: [] as number[], body: '' });

    return (
        <Panel title="New chat" description="Start a thread with an agent, with people, or both.">
            <form
                className="space-y-4"
                onSubmit={(event) => {
                    event.preventDefault();
                    form.post('/chat');
                }}
            >
                {agents.length > 0 && (
                    <Field
                        label="Agent"
                        error={form.errors.agent_id}
                        hint="The agent answers every message in the thread unless you mention someone else."
                    >
                        <Select
                            value={form.data.agent_id}
                            onChange={(event) => form.setData('agent_id', Number(event.target.value))}
                        >
                            <option value={0}>No agent</option>
                            {agents.map((agent) => (
                                <option key={agent.id} value={agent.id}>
                                    {agent.name}
                                </option>
                            ))}
                        </Select>
                    </Field>
                )}
                <div>
                    <span className="mb-1.5 block text-sm font-medium text-foreground">People</span>
                    <PeoplePicker
                        people={staff}
                        chosen={form.data.user_ids}
                        onChange={(ids) => form.setData('user_ids', ids)}
                    />
                    {form.errors.user_ids && <p className="mt-1 text-sm text-destructive">{form.errors.user_ids}</p>}
                </div>
                <Field label="Title" error={form.errors.title} hint="Optional. Untitled chats show who's in them.">
                    <Input value={form.data.title} onChange={(event) => form.setData('title', event.target.value)} />
                </Field>
                <Field label="Message" error={form.errors.body}>
                    <Textarea
                        rows={4}
                        value={form.data.body}
                        placeholder="What do you need to work through?"
                        onChange={(event) => form.setData('body', event.target.value)}
                    />
                </Field>
                <div className="flex gap-2">
                    <Button type="submit" disabled={form.processing}>
                        Start chat
                    </Button>
                    <Button type="button" variant="outline" className="lg:hidden" onClick={onCancel}>
                        Cancel
                    </Button>
                </div>
            </form>
        </Panel>
    );
}
