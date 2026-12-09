import { Form } from '@inertiajs/react';

import { Button, Panel, inputClass } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Area {
    key: string;
    label: string;
    module: string;
    who: string;
    sub_brands: boolean;
}

const whoOptions = [
    { value: 'contacts', label: 'Every contact' },
    { value: 'billing', label: 'Billing contacts' },
    { value: 'primary', label: 'Primary contact' },
    { value: 'nobody', label: 'No one' },
];

export default function PortalAccess({ areas }: { areas: Area[] }) {
    const modules = [...new Set(areas.map((area) => area.module))];

    return (
        <SettingsLayout
            title="Portal access"
            description="Choose which of a client's contacts can open each part of the portal. Every contact with a login sees all of it until you narrow a part here. Mark billing and primary contacts on each client's Contacts tab. With sub-brands, a parent client's contacts also see its sub-brands' records."
        >
            <Form action="/settings/portal-access" method="put" className="space-y-6">
                {({ errors, processing }) => (
                    <>
                        {errors.access && <p className="text-sm text-destructive">{errors.access}</p>}
                        {modules.map((module) => (
                            <Panel key={module} title={module}>
                                <div className="space-y-3">
                                    {areas
                                        .filter((area) => area.module === module)
                                        .map((area) => (
                                            <div
                                                key={area.key}
                                                className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2"
                                            >
                                                <span className="text-sm">
                                                    <span className="block text-foreground">{area.label}</span>
                                                    <code className="text-xs text-muted-foreground">{area.key}</code>
                                                </span>
                                                <div className="flex shrink-0 flex-wrap items-center gap-3">
                                                    <label className="flex items-center gap-2 text-sm text-muted-foreground">
                                                        <input
                                                            type="checkbox"
                                                            name="sub_brands[]"
                                                            value={area.key}
                                                            defaultChecked={area.sub_brands}
                                                            className="size-4"
                                                        />
                                                        With sub-brands
                                                    </label>
                                                    <div className="w-48">
                                                        <select
                                                            name="access[]"
                                                            defaultValue={`${area.key}=${area.who}`}
                                                            aria-label={`Who can ${area.label.toLowerCase()}`}
                                                            className={inputClass}
                                                        >
                                                            {whoOptions.map((option) => (
                                                                <option
                                                                    key={option.value}
                                                                    value={`${area.key}=${option.value}`}
                                                                >
                                                                    {option.label}
                                                                </option>
                                                            ))}
                                                            {area.who === 'custom' && (
                                                                <option value={`${area.key}=custom`}>
                                                                    Custom conditions
                                                                </option>
                                                            )}
                                                        </select>
                                                    </div>
                                                </div>
                                            </div>
                                        ))}
                                </div>
                            </Panel>
                        ))}
                        <Button type="submit" disabled={processing}>
                            Save portal access
                        </Button>
                    </>
                )}
            </Form>
        </SettingsLayout>
    );
}
