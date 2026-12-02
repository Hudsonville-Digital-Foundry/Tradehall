import { Panel, PageHeader } from '@/components/ui';
import AppLayout from '@/layouts/AppLayout';

interface Manifest {
    id: string;
    name: string;
    version: string;
    description: string;
}

export default function Dashboard({ clients, modules }: { clients: number; modules: Manifest[] }) {
    return (
        <AppLayout title="Dashboard">
            <PageHeader title="Dashboard" description={`${clients} clients`} />
            <Panel title="Installed modules">
                <ul className="divide-y divide-stone-100">
                    {modules.map((module) => (
                        <li key={module.id} className="flex items-baseline justify-between py-2 text-sm">
                            <span>
                                <span className="font-medium">{module.name}</span>
                                <span className="ml-2 text-stone-500">{module.description}</span>
                            </span>
                            <span className="text-xs text-stone-400">v{module.version}</span>
                        </li>
                    ))}
                </ul>
            </Panel>
        </AppLayout>
    );
}
