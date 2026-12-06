import {
    Activity,
    Bot,
    Briefcase,
    Calendar,
    ChartColumn,
    ClipboardList,
    Circle,
    Clock,
    CreditCard,
    FileText,
    Folder,
    Globe,
    House,
    Inbox,
    Kanban,
    LayoutDashboard,
    LifeBuoy,
    Mail,
    MessagesSquare,
    MessageSquare,
    Presentation,
    Receipt,
    Settings,
    ShieldCheck,
    Signature,
    Users,
    Workflow,
    Wrench,
    type LucideIcon,
} from 'lucide-react';

/**
 * The icons a sidebar entry may name in its Icon field. Modules pick from this list so the bundle
 * carries only these, not every Lucide icon. Add one here when a module needs it.
 */
export const navIcons: Record<string, LucideIcon> = {
    activity: Activity,
    bot: Bot,
    briefcase: Briefcase,
    calendar: Calendar,
    'chart-column': ChartColumn,
    'clipboard-list': ClipboardList,
    clock: Clock,
    'credit-card': CreditCard,
    'file-text': FileText,
    folder: Folder,
    globe: Globe,
    home: House,
    inbox: Inbox,
    kanban: Kanban,
    'layout-dashboard': LayoutDashboard,
    'life-buoy': LifeBuoy,
    mail: Mail,
    'message-square': MessageSquare,
    'messages-square': MessagesSquare,
    presentation: Presentation,
    receipt: Receipt,
    settings: Settings,
    'shield-check': ShieldCheck,
    signature: Signature,
    users: Users,
    workflow: Workflow,
    wrench: Wrench,
};

export function navIcon(name: string | undefined): LucideIcon {
    return (name && navIcons[name]) || Circle;
}
