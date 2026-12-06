import { Link, router } from '@inertiajs/react';

import { Button, ButtonLink, Cell, PageHeader, Panel, Table } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';
import { formatDate } from '@/lib/format';

import type { ContractTemplate } from '../types';

export default function TemplatesIndex({ templates }: { templates: ContractTemplate[] }) {
    const remove = (template: ContractTemplate) => {
        if (confirm(`Delete the template "${template.name}"? Contracts started from it keep their text.`)) {
            router.delete(`/contract-templates/${template.id}`);
        }
    };

    return (
        <AppLayout title="Contract templates">
            <PageHeader
                title="Contract templates"
                description="Reusable contract text. {client}, {business}, and {date} are filled in when a contract starts from one."
                actions={<ButtonLink href="/contract-templates/create">New template</ButtonLink>}
            />
            <Panel>
                <Table headers={['Template', 'Updated', '']} hideOnPhones={[2]} empty="No templates yet.">
                    {templates.map((template) => (
                        <tr key={template.id}>
                            <Cell>
                                <Link
                                    href={`/contract-templates/${template.id}/edit`}
                                    className="font-medium text-primary hover:underline"
                                >
                                    {template.name}
                                </Link>
                            </Cell>
                            <Cell>{formatDate(template.updated_at)}</Cell>
                            <Cell className="text-right">
                                <Button variant="ghost" size="sm" onClick={() => remove(template)}>
                                    Delete
                                </Button>
                            </Cell>
                        </tr>
                    ))}
                </Table>
            </Panel>
        </AppLayout>
    );
}
