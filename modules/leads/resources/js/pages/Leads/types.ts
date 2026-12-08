export type Stage = 'new' | 'checkup_booked' | 'checkup_done' | 'proposal_sent' | 'won' | 'lost';
export type Source = 'referral' | 'website' | 'event' | 'outreach' | 'other';

export interface Partner {
    id: number;
    name: string;
    company: string | null;
    kind: string;
    email: string | null;
    phone: string | null;
    notes: string | null;
}

export interface PartnerStats {
    referred: number;
    open: number;
    won: number;
    last_referred_at: string | null;
}

export interface Lead {
    id: number;
    company: string;
    contact_name: string | null;
    email: string | null;
    phone: string | null;
    stage: Stage;
    source: Source;
    partner_id: number | null;
    client_id: number | null;
    follow_up_on: string | null;
    notes: string | null;
    lost_reason: string | null;
    stage_changed_at: string;
    converted_at: string | null;
    created_at: string;
    partner?: Partner;
    client?: { id: number; name: string };
}

export interface LeadActivity {
    id: number;
    kind: 'created' | 'note' | 'stage' | 'converted';
    body: string;
    /** The body rendered from Markdown. */
    body_html?: string;
    from_stage: Stage | null;
    to_stage: Stage | null;
    created_at: string;
    user?: { id: number; name: string };
}

export const stages: { value: Stage; label: string }[] = [
    { value: 'new', label: 'New' },
    { value: 'checkup_booked', label: 'Checkup booked' },
    { value: 'checkup_done', label: 'Checkup done' },
    { value: 'proposal_sent', label: 'Proposal sent' },
    { value: 'won', label: 'Won' },
    { value: 'lost', label: 'Lost' },
];

export const openStages = stages.filter((s) => s.value !== 'won' && s.value !== 'lost');

export const sources: { value: Source; label: string }[] = [
    { value: 'referral', label: 'Referral' },
    { value: 'website', label: 'Website' },
    { value: 'event', label: 'Event' },
    { value: 'outreach', label: 'Outreach' },
    { value: 'other', label: 'Other' },
];

export const partnerKinds: { value: string; label: string }[] = [
    { value: 'insurance', label: 'Insurance agent' },
    { value: 'accounting', label: 'Accountant' },
    { value: 'legal', label: 'Attorney' },
    { value: 'banking', label: 'Banker' },
    { value: 'vendor', label: 'Vendor' },
    { value: 'client', label: 'Client' },
    { value: 'other', label: 'Other' },
];

export function stageLabel(stage: Stage): string {
    return stages.find((s) => s.value === stage)?.label ?? stage;
}

export function sourceLabel(source: Source): string {
    return sources.find((s) => s.value === source)?.label ?? source;
}

export function kindLabel(kind: string): string {
    return partnerKinds.find((k) => k.value === kind)?.label ?? kind;
}

export function isOpen(lead: Lead): boolean {
    return lead.stage !== 'won' && lead.stage !== 'lost';
}

export function isDue(lead: Lead, today: string): boolean {
    return isOpen(lead) && lead.follow_up_on !== null && lead.follow_up_on <= today;
}
