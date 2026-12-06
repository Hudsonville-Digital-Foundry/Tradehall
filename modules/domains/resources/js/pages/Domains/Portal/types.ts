import type { DnsRecord } from '../shared';

export interface PortalDomain {
    id: number;
    name: string;
    sections: string[];
    days_left?: number;
    registration?: {
        managed_here: boolean;
        status: string | null;
        registered_on: string | null;
        expires_on: string | null;
        auto_renew: boolean | null;
        registrant: string | null;
    };
    security?: { locked: boolean | null; privacy_mode: string | null; ssl_mode: string | null; dnssec: string | null };
    name_servers?: string[];
    dns_records?: DnsRecord[];
}
