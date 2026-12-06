import { Link, router, useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { type CustomFieldDefinition, type CustomFieldType, typeLabels } from '@/components/CustomFields';
import { Badge, Button, Checkbox, Field, Input, Panel, Select, Textarea } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

type Definition = Omit<CustomFieldDefinition, 'filterable' | 'choices'>;

interface Entity {
    key: string;
    label: string;
    module: string;
    portal: boolean;
    fields: Definition[];
}

const typeHints: Record<CustomFieldType, string> = {
    text: 'A line of text, such as a referral source.',
    long_text: 'Several lines, such as access instructions.',
    number: 'A number, such as seats or square feet.',
    date: 'A date, such as a renewal date.',
    select: 'One choice from a list, such as a lead stage.',
    multi_select: 'Any number of choices from a list, such as services used.',
    checkbox: 'Yes or no, such as "Signed NDA".',
    url: 'A web address, such as a shared folder.',
    user: 'A staff member, such as the account manager.',
};

export default function CustomFields({
    entities,
    entity,
    types,
}: {
    entities: Entity[];
    entity: string;
    types: CustomFieldType[];
}) {
    const current = entities.find((item) => item.key === entity) ?? entities[0];
    const [editing, setEditing] = useState<number | null>(null);

    function move(index: number, by: number) {
        const ids = current.fields.map((field) => field.id);
        const [moved] = ids.splice(index, 1);
        ids.splice(index + by, 0, moved);
        router.put('/settings/custom-fields/order', { entity: current.key, fields: ids }, { preserveScroll: true });
    }

    function remove(field: Definition) {
        if (!window.confirm(`Remove ${field.label}? Every record's value for it is deleted too.`)) return;
        router.delete(`/settings/custom-fields/${field.id}`, { preserveScroll: true });
    }

    return (
        <SettingsLayout
            title="Custom fields"
            description="Add your own fields to clients and other records, such as a lead stage or referral source. Staff fill them on each record's page, lists filter by them, and automations and AI agents can read and set them."
        >
            <nav className="-mx-4 mb-6 flex gap-2 overflow-x-auto px-4 pb-1 md:mx-0 md:flex-wrap md:px-0">
                {entities.map((item) => (
                    <Link
                        key={item.key}
                        href={`/settings/custom-fields?entity=${item.key}`}
                        preserveScroll
                        className={`shrink-0 rounded-full px-3 py-1 text-sm ${item.key === current.key ? 'bg-foreground text-background' : 'bg-card text-muted-foreground ring-1 ring-border hover:bg-accent'}`}
                    >
                        {item.label}
                        {item.fields.length > 0 && <span className="ml-1.5 opacity-70">{item.fields.length}</span>}
                    </Link>
                ))}
            </nav>

            <div className="space-y-6">
                <Panel
                    title={`Fields on ${current.label.toLowerCase()}`}
                    description="In the order forms and pages show them."
                >
                    {current.fields.length === 0 ? (
                        <p className="py-4 text-center text-sm text-muted-foreground">
                            No custom fields on {current.label.toLowerCase()} yet.
                        </p>
                    ) : (
                        <ul className="-my-2 divide-y">
                            {current.fields.map((field, index) => (
                                <li key={field.id} className="py-3">
                                    {editing === field.id ? (
                                        <FieldForm
                                            entity={current}
                                            types={types}
                                            field={field}
                                            onDone={() => setEditing(null)}
                                        />
                                    ) : (
                                        <div className="flex flex-wrap items-center gap-3">
                                            <div className="min-w-0 flex-1">
                                                <p className="font-medium text-foreground">{field.label}</p>
                                                <p className="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
                                                    <code className="rounded bg-muted px-1 py-0.5">{field.key}</code>
                                                    <span>{typeLabels[field.type]}</span>
                                                    {field.options && field.options.length > 0 && (
                                                        <span className="truncate">({field.options.join(', ')})</span>
                                                    )}
                                                </p>
                                                <div className="mt-1.5 flex flex-wrap gap-1">
                                                    {field.required && <Badge tone="warn">Required</Badge>}
                                                    {field.show_in_list && <Badge tone="neutral">In lists</Badge>}
                                                    {field.visible_to_client && (
                                                        <Badge tone="good">Clients see it</Badge>
                                                    )}
                                                </div>
                                            </div>
                                            <div className="flex items-center gap-1">
                                                <Button
                                                    size="icon"
                                                    variant="ghost"
                                                    aria-label={`Move ${field.label} up`}
                                                    disabled={index === 0}
                                                    onClick={() => move(index, -1)}
                                                >
                                                    ↑
                                                </Button>
                                                <Button
                                                    size="icon"
                                                    variant="ghost"
                                                    aria-label={`Move ${field.label} down`}
                                                    disabled={index === current.fields.length - 1}
                                                    onClick={() => move(index, 1)}
                                                >
                                                    ↓
                                                </Button>
                                                <Button
                                                    size="sm"
                                                    variant="outline"
                                                    onClick={() => setEditing(field.id)}
                                                >
                                                    Edit
                                                </Button>
                                                <Button
                                                    size="sm"
                                                    variant="ghost"
                                                    className="text-destructive"
                                                    onClick={() => remove(field)}
                                                >
                                                    Remove
                                                </Button>
                                            </div>
                                        </div>
                                    )}
                                </li>
                            ))}
                        </ul>
                    )}
                </Panel>

                <Panel
                    title="Add a field"
                    description={`A new field on every ${current.label.toLowerCase().replace(/s$/, '')}.`}
                >
                    <FieldForm key={current.key} entity={current} types={types} />
                </Panel>
            </div>
        </SettingsLayout>
    );
}

function FieldForm({
    entity,
    types,
    field,
    onDone,
}: {
    entity: Entity;
    types: CustomFieldType[];
    field?: Definition;
    onDone?: () => void;
}) {
    const form = useForm({
        entity: entity.key,
        label: field?.label ?? '',
        key: field?.key ?? '',
        type: field?.type ?? ('text' as CustomFieldType),
        options: field?.options ?? [],
        help: field?.help ?? '',
        required: field?.required ?? false,
        show_in_list: field?.show_in_list ?? false,
        visible_to_client: field?.visible_to_client ?? false,
    });
    const errors = form.errors as Record<string, string | undefined>;
    const hasOptions = form.data.type === 'select' || form.data.type === 'multi_select';
    const optionError = Object.entries(errors).find(([key]) => key.startsWith('options'))?.[1];

    function submit(event: FormEvent) {
        event.preventDefault();
        const options = { preserveScroll: true, onSuccess: () => (field ? onDone?.() : form.reset()) };
        if (field) {
            form.put(`/settings/custom-fields/${field.id}`, options);
        } else {
            form.post('/settings/custom-fields', options);
        }
    }

    return (
        <form onSubmit={submit} className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Label" error={errors.label}>
                    <Input value={form.data.label} onChange={(event) => form.setData('label', event.target.value)} />
                </Field>
                <Field
                    label="Type"
                    error={errors.type}
                    hint={field ? "A field's type can't change." : typeHints[form.data.type]}
                >
                    <Select
                        value={form.data.type}
                        disabled={Boolean(field)}
                        onChange={(event) => form.setData('type', event.target.value as CustomFieldType)}
                    >
                        {types.map((type) => (
                            <option key={type} value={type}>
                                {typeLabels[type]}
                            </option>
                        ))}
                    </Select>
                </Field>
            </div>
            {!field && (
                <Field
                    label="Key (optional)"
                    error={errors.key}
                    hint="What automations, the API, and agents call it. Made from the label if you leave it blank, and it never changes."
                >
                    <Input
                        value={form.data.key}
                        placeholder="lead_stage"
                        onChange={(event) => form.setData('key', event.target.value)}
                    />
                </Field>
            )}
            {hasOptions && (
                <Field label="Choices" error={optionError} hint="One per line, in the order to offer them.">
                    <Textarea
                        rows={4}
                        value={form.data.options.join('\n')}
                        onChange={(event) => form.setData('options', event.target.value.split('\n'))}
                        onBlur={() =>
                            form.setData('options', form.data.options.map((option) => option.trim()).filter(Boolean))
                        }
                    />
                </Field>
            )}
            <Field label="Help text (optional)" error={errors.help} hint="Shown under the field on forms.">
                <Input value={form.data.help} onChange={(event) => form.setData('help', event.target.value)} />
            </Field>
            <div className="space-y-2">
                <label className="flex items-start gap-2 text-sm">
                    <Checkbox
                        className="mt-0.5"
                        checked={form.data.required}
                        onChange={(event) => form.setData('required', event.target.checked)}
                    />
                    <span>
                        <span className="font-medium text-foreground">Required</span>
                        <span className="block text-muted-foreground">Staff must fill it in before saving.</span>
                    </span>
                </label>
                <label className="flex items-start gap-2 text-sm">
                    <Checkbox
                        className="mt-0.5"
                        checked={form.data.show_in_list}
                        onChange={(event) => form.setData('show_in_list', event.target.checked)}
                    />
                    <span>
                        <span className="font-medium text-foreground">Show in lists</span>
                        <span className="block text-muted-foreground">
                            Add a column for it on the {entity.label.toLowerCase()} list.
                        </span>
                    </span>
                </label>
                {entity.portal && (
                    <label className="flex items-start gap-2 text-sm">
                        <Checkbox
                            className="mt-0.5"
                            checked={form.data.visible_to_client}
                            onChange={(event) => form.setData('visible_to_client', event.target.checked)}
                        />
                        <span>
                            <span className="font-medium text-foreground">Clients see it</span>
                            <span className="block text-muted-foreground">
                                Show its value, read-only, in the client portal.
                            </span>
                        </span>
                    </label>
                )}
            </div>
            <div className="flex gap-2">
                <Button type="submit" disabled={form.processing}>
                    {field ? 'Save field' : 'Add field'}
                </Button>
                {field && (
                    <Button type="button" variant="ghost" onClick={onDone}>
                        Cancel
                    </Button>
                )}
            </div>
        </form>
    );
}
