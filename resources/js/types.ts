export interface AuthUser {
    id: number;
    name: string;
    email: string;
    is_staff: boolean;
}

export interface NavItem {
    label: string;
    href: string;
}

export interface SharedProps {
    name: string;
    auth: { user: AuthUser | null };
    navigation: NavItem[];
    status: string | null;
    [key: string]: unknown;
}

export interface Client {
    id: number;
    name: string;
    email: string | null;
    phone: string | null;
    notes: string | null;
    created_at: string;
}

export interface ClientTab {
    label: string;
    href: string;
}

export interface UserSummary {
    id: number;
    name: string;
    email: string;
}

export interface Activity {
    id: number;
    module: string;
    description: string;
    url: string | null;
    created_at: string;
    user?: UserSummary | null;
}
