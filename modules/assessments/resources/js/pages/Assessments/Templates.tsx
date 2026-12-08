import { Link, router } from '@inertiajs/react';

import { Badge, Button, Panel } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface TemplateRow {
    id: number;
    name: string;
    description: string | null;
    active: boolean;
    sections: number;
    items: number;
}

export default function AssessmentTemplates({ templates }: { templates: TemplateRow[] }) {
    return (
        <SettingsLayout
            title="Checkup checklists"
            description="The questions a Tech Checkup asks. A checkup copies its checklist when it starts, so changes here apply to the next checkup, not ones underway."
        >
            <Panel
                title="Checklists"
                actions={
                    <Button size="sm" variant="outline" onClick={() => router.post('/settings/checkups')}>
                        New empty checklist
                    </Button>
                }
            >
                <div className="space-y-3">
                    {templates.map((template) => (
                        <div
                            key={template.id}
                            className="flex flex-wrap items-start justify-between gap-3 rounded-lg border p-4"
                        >
                            <div className="min-w-0">
                                <div className="flex flex-wrap items-center gap-2 font-medium text-foreground">
                                    <Link
                                        href={`/settings/checkups/${template.id}/edit`}
                                        className="text-primary hover:underline"
                                    >
                                        {template.name}
                                    </Link>
                                    {!template.active && <Badge tone="neutral">Off</Badge>}
                                </div>
                                <div className="text-sm text-muted-foreground">
                                    {template.sections} sections, {template.items} questions
                                </div>
                                {template.description && (
                                    <p className="mt-1 text-sm text-muted-foreground">{template.description}</p>
                                )}
                            </div>
                            <div className="flex gap-2">
                                <Button
                                    size="sm"
                                    variant="ghost"
                                    onClick={() => router.post('/settings/checkups', { copy_from: template.id })}
                                >
                                    Copy
                                </Button>
                                <Link
                                    href={`/settings/checkups/${template.id}/edit`}
                                    className="inline-flex h-8 items-center rounded-md border px-3 text-sm text-foreground hover:bg-accent"
                                >
                                    Edit
                                </Link>
                            </div>
                        </div>
                    ))}
                    {templates.length === 0 && (
                        <p className="text-sm text-muted-foreground">No checklists. Add one to run checkups.</p>
                    )}
                </div>
            </Panel>
        </SettingsLayout>
    );
}
