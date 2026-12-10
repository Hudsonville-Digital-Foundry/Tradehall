export interface AgentTool {
    name: string;
    approval: boolean;
}

export interface Personality {
    tone: string;
    length: string;
    sign_off: string;
    notes: string;
}

export interface Agent {
    id: number;
    name: string;
    description: string | null;
    model: string;
    effort: string;
    instructions: string;
    personality: Personality | null;
    tools: AgentTool[];
    signals: string[];
    intake_key: string | null;
    monthly_budget_cents: number | null;
    daily_at: string | null;
    daily_task: string | null;
    active: boolean;
}

export interface MonthUsage {
    month: string;
    spent: string;
    spent_micros: number;
    budget: string;
    budget_cents: number;
    agents: { agent_id: number; name: string; spent: string; budget?: string; runs: number }[];
    other: { purpose: string; spent: string; calls: number }[];
    calls: number;
}

export type RunStatus = 'queued' | 'running' | 'waiting' | 'completed' | 'failed' | 'cancelled';

export interface AgentRun {
    id: number;
    agent_id: number;
    trigger: 'manual' | 'signal' | 'intake' | 'chat' | 'daily';
    signal_key: string | null;
    input: string;
    status: RunStatus;
    transcript: TranscriptMessage[];
    output: string | null;
    error: string | null;
    input_tokens: number;
    output_tokens: number;
    created_at: string;
    finished_at: string | null;
    agent?: Agent;
    client?: { id: number; name: string } | null;
}

export interface AgentAction {
    id: number;
    agent_run_id: number;
    tool: string;
    arguments: Record<string, unknown>;
    status: 'pending' | 'done' | 'rejected' | 'failed';
    result: unknown;
    created_at: string;
    agent?: Agent;
}

export interface TranscriptBlock {
    type: string;
    text?: string;
    name?: string;
    input?: unknown;
    content?: unknown;
    is_error?: boolean;
}

/** One thing the agent did, as the server prepared it: its words come as rendered Markdown. */
export interface RunStep {
    type: 'text' | 'tool_use' | 'tool_result';
    html?: string;
    name?: string;
    input?: unknown;
    content?: unknown;
    is_error?: boolean;
}

export interface TranscriptMessage {
    role: 'user' | 'assistant';
    content: string | TranscriptBlock[];
}

export const runTone = {
    queued: 'neutral',
    running: 'warn',
    waiting: 'warn',
    completed: 'good',
    failed: 'bad',
    cancelled: 'neutral',
} as const;
