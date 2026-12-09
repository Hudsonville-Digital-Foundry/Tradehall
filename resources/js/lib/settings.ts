import { Building2, Cog, LayoutGrid, Plug, User, Users, type LucideIcon } from 'lucide-react';

import type { SettingsSection } from '@/types';

const GROUPS: Record<string, { label: string; icon: LucideIcon }> = {
    account: { label: 'Your account', icon: User },
    team: { label: 'Team and access', icon: Users },
    workspace: { label: 'Workspace', icon: Building2 },
    services: { label: 'Services', icon: LayoutGrid },
    connections: { label: 'Connections', icon: Plug },
    system: { label: 'System', icon: Cog },
};

export interface SettingsGroup {
    key: string;
    label: string;
    icon: LucideIcon;
    /** The group's menu entries, each with the tabs beneath it. */
    pages: { page: SettingsSection; tabs: SettingsSection[] }[];
}

/** The sections as the menu shows them: grouped in the server's order, tabs folded under their page. */
export function settingsGroups(sections: SettingsSection[]): SettingsGroup[] {
    const groups: SettingsGroup[] = [];
    for (const section of sections) {
        if (section.parent) continue;
        let group = groups.find((g) => g.key === section.group);
        if (!group) {
            const known = GROUPS[section.group];
            group = {
                key: section.group,
                label: known?.label ?? section.group.charAt(0).toUpperCase() + section.group.slice(1),
                icon: known?.icon ?? LayoutGrid,
                pages: [],
            };
            groups.push(group);
        }
        group.pages.push({ page: section, tabs: sections.filter((s) => s.parent === section.href) });
    }

    return groups;
}

/** Whether the path is the section's page or a page beneath it, such as a role's edit form. */
export function isAt(path: string, href: string): boolean {
    return path === href || path.startsWith(`${href}/`);
}

/** The section the path belongs to, preferring the longest match so /settings/branding/theme beats /settings/branding. */
export function currentSection(sections: SettingsSection[], path: string): SettingsSection | undefined {
    return sections.filter((section) => isAt(path, section.href)).sort((a, b) => b.href.length - a.href.length)[0];
}

/** The tabs to show on the path's page: its parent and the parent's other tabs, or none for a page without tabs. */
export function tabsFor(sections: SettingsSection[], path: string): SettingsSection[] {
    const current = currentSection(sections, path);
    if (!current) return [];
    const parentHref = current.parent ?? current.href;
    const parent = sections.find((s) => s.href === parentHref);
    const children = sections.filter((s) => s.parent === parentHref);
    if (!parent || children.length === 0) return [];

    return [parent, ...children];
}

/** Whether every word of the query is in the section's label, description, or keywords. */
export function matchesSetting(section: SettingsSection, query: string): boolean {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    const text = [section.label, section.tab ?? '', section.description, ...(section.keywords ?? [])]
        .join(' ')
        .toLowerCase();

    return words.every((word) => text.includes(word));
}
