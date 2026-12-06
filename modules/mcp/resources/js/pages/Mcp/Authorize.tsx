import { router } from '@inertiajs/react';

import { Button, PageHeader, Panel } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface AuthorizeRequest {
    client_id: string;
    redirect_uri: string;
    state: string;
    code_challenge: string;
}

interface Props {
    client_name: string;
    redirect_host: string;
    request: AuthorizeRequest | null;
    problem: string | null;
}

export default function Authorize({ client_name, redirect_host, request, problem }: Props) {
    if (problem || !request) {
        return (
            <AppLayout title="Connect an app">
                <PageHeader title="Connect an app" />
                <Panel>
                    <p className="text-sm text-foreground">{problem}</p>
                </Panel>
            </AppLayout>
        );
    }

    const decide = (approve: boolean) => router.post('/oauth/authorize', { ...request, approve });

    return (
        <AppLayout title="Connect an app">
            <PageHeader title={`Connect ${client_name}?`} />
            <Panel>
                <div className="max-w-xl space-y-4 text-sm text-foreground">
                    <p>
                        <span className="font-medium">{client_name}</span> wants to work in Tradehall as you. It will be
                        able to read and change clients, invoices, tickets, projects, and time, with the same
                        permissions your account has.
                    </p>
                    <p>
                        Anything it does is recorded under your name. You can disconnect it at any time from AI
                        connections.
                    </p>
                    <p className="text-muted-foreground">After you answer, you'll go back to {redirect_host}.</p>
                    <div className="flex gap-2">
                        <Button onClick={() => decide(true)}>Allow</Button>
                        <Button variant="outline" onClick={() => decide(false)}>
                            Deny
                        </Button>
                    </div>
                </div>
            </Panel>
        </AppLayout>
    );
}
