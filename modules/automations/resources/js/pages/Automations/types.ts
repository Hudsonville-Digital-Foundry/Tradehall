export type Status = 'active' | 'paused';
export type RunStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'skipped' | 'cancelled';
export type DraftStatus = 'drafting' | 'ready' | 'approved' | 'rejected' | 'discarded';

export interface Call {
    kind: 'http' | 'mail' | 'tool';
    summary: string;
    performed: boolean;
    error?: string;
    domain?: string;
    secret?: string;
    tool?: string;
}

export interface Sample {
    event_id: number | null;
    label: string;
    calls: Call[];
    logs: string[];
    error?: string;
}

export interface DryRun {
    samples: Sample[];
    domains: string[];
    secrets: string[];
    missing_secrets: string[];
    failures: number;
}

export interface Version {
    id: number;
    automation_id: number;
    number: number;
    trigger: string;
    code: string;
    allowed_domains: string[];
    source: 'written' | 'drafted';
    prompt: string | null;
    summary: string | null;
    dry_run: DryRun | null;
    created_at: string;
    creator?: { id: number; name: string } | null;
}

export interface Automation {
    id: number;
    name: string;
    description: string | null;
    user_id: number;
    trigger: string;
    version_id: number | null;
    status: Status;
    paused_reason: string | null;
    consecutive_failures: number;
    last_run_at: string | null;
    version?: Version | null;
}

export interface Run {
    id: number;
    automation_id: number;
    version_id: number;
    event_id: number | null;
    dry_run: boolean;
    status: RunStatus;
    attempts: number;
    logs: string[];
    calls: Call[];
    error: string | null;
    duration_ms: number;
    created_at: string;
    automation?: Automation;
    version?: Version;
    event?: { id: number; key: string; payload: unknown; created_at: string } | null;
}

export interface Draft {
    id: number;
    automation_id: number | null;
    prompt: string;
    status: DraftStatus;
    name: string | null;
    trigger: string | null;
    code: string | null;
    summary: string | null;
    allowed_domains: string[];
    dry_run: DryRun | null;
    notes: string | null;
    agent_run_id: number | null;
    created_at: string;
    requester?: { id: number; name: string };
    role?: { id: number; name: string };
    automation?: Automation | null;
}

export interface Trigger {
    key: string;
    label: string;
    description: string;
    example: string;
}

export const runTone = {
    queued: 'neutral',
    running: 'warn',
    succeeded: 'good',
    failed: 'bad',
    skipped: 'neutral',
    cancelled: 'neutral',
} as const;

export const codeClass =
    'block w-full rounded-md border border-input bg-muted px-3 py-2 font-mono text-xs leading-5 sm:text-sm';

export function triggerLabel(triggers: Trigger[], key: string): string {
    return triggers.find((trigger) => trigger.key === key)?.label ?? key;
}
