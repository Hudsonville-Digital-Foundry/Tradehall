/**
 * Custom fields on any record page: the panel on a staff record page, the read-only block on a
 * portal page, the inputs on a create form, and the filters and columns of a list. Core sends the
 * props (fields.PanelFor, fields.PortalPanelFor, fields.ListPageFor), so a module page only
 * places these components.
 */
import { router, useForm } from '@inertiajs/react';
import { type FormEvent, type ReactNode, useState } from 'react';

import { Badge, Button, Cell, Checkbox, Field, Input, Panel, Select, Textarea } from '@/components/ui';
import { formatDate } from '@/lib/format';

export type CustomFieldType =
    | 'text'
    | 'long_text'
    | 'number'
    | 'date'
    | 'select'
    | 'multi_select'
    | 'checkbox'
    | 'url'
    | 'user';

export type CustomValue = string | number | boolean | string[] | null | undefined;

export interface CustomFieldDefinition {
    id: number;
    entity: string;
    key: string;
    label: string;
    type: CustomFieldType;
    options: string[] | null;
    help: string | null;
    required: boolean;
    show_in_list: boolean;
    visible_to_client: boolean;
    position: number;
    filterable: boolean;
    choices: { value: string; label: string }[];
}

export type CustomValues = Record<string, CustomValue>;

export interface CustomFieldPanel {
    entity: string;
    action: string;
    fields: CustomFieldDefinition[];
    values: CustomValues;
    can_edit: boolean;
}

export interface CustomFieldList {
    entity: string;
    fields: CustomFieldDefinition[];
    values: Record<string, CustomValues>;
    filters: Record<string, string>;
    sort: string;
    direction: 'asc' | 'desc';
}

export const typeLabels: Record<CustomFieldType, string> = {
    text: 'Text',
    long_text: 'Long text',
    number: 'Number',
    date: 'Date',
    select: 'Dropdown',
    multi_select: 'Multiple choice',
    checkbox: 'Checkbox',
    url: 'Link',
    user: 'Staff member',
};

/** A value as text, for lists, exports, and read-only blocks. */
export function formatCustomValue(field: CustomFieldDefinition, value: CustomValue): string {
    if (value === null || value === undefined || value === '') return '';
    switch (field.type) {
        case 'checkbox':
            return value ? 'Yes' : 'No';
        case 'multi_select':
            return Array.isArray(value) ? value.join(', ') : String(value);
        case 'date':
            return formatDate(String(value));
        case 'number':
            return Number(value).toLocaleString();
        case 'user':
            return field.choices.find((choice) => choice.value === String(value))?.label ?? 'Former staff member';
        default:
            return String(value);
    }
}

export function CustomValueView({ field, value }: { field: CustomFieldDefinition; value: CustomValue }) {
    const text = formatCustomValue(field, value);
    if (text === '') return <span className="text-muted-foreground">None</span>;
    if (field.type === 'url') {
        return (
            <a href={String(value)} target="_blank" rel="noreferrer" className="break-all text-primary hover:underline">
                {text}
            </a>
        );
    }
    if (field.type === 'multi_select' && Array.isArray(value)) {
        return (
            <span className="flex flex-wrap gap-1">
                {value.map((choice) => (
                    <Badge key={choice} tone="neutral">
                        {choice}
                    </Badge>
                ))}
            </span>
        );
    }

    return <span className="whitespace-pre-line">{text}</span>;
}

/** One field's input. Values stay as the form holds them; the server cleans them. */
export function CustomFieldInput({
    field,
    value,
    onChange,
    error,
}: {
    field: CustomFieldDefinition;
    value: CustomValue;
    onChange: (value: CustomValue) => void;
    error?: string;
}) {
    const label = field.required ? `${field.label} *` : field.label;
    const hint = field.help ?? undefined;
    const invalid = error ? true : undefined;

    if (field.type === 'checkbox') {
        return (
            <div>
                <label className="flex items-center gap-2 text-sm font-medium text-foreground">
                    <Checkbox checked={value === true} onChange={(event) => onChange(event.target.checked)} />
                    {label}
                </label>
                {hint && !error && <span className="mt-1 block text-xs text-muted-foreground">{hint}</span>}
                {error && <span className="mt-1 block text-sm text-destructive">{error}</span>}
            </div>
        );
    }

    if (field.type === 'multi_select') {
        const chosen = Array.isArray(value) ? value : [];
        return (
            <fieldset>
                <legend className="mb-1.5 block text-sm font-medium text-foreground">{label}</legend>
                <div className="flex flex-wrap gap-x-4 gap-y-2">
                    {field.choices.map((choice) => (
                        <label key={choice.value} className="flex items-center gap-2 text-sm text-foreground">
                            <Checkbox
                                checked={chosen.includes(choice.value)}
                                onChange={(event) =>
                                    onChange(
                                        event.target.checked
                                            ? [...chosen, choice.value]
                                            : chosen.filter((item) => item !== choice.value),
                                    )
                                }
                            />
                            {choice.label}
                        </label>
                    ))}
                </div>
                {hint && !error && <span className="mt-1 block text-xs text-muted-foreground">{hint}</span>}
                {error && <span className="mt-1 block text-sm text-destructive">{error}</span>}
            </fieldset>
        );
    }

    let input: ReactNode;
    switch (field.type) {
        case 'long_text':
            input = (
                <Textarea
                    rows={3}
                    value={String(value ?? '')}
                    aria-invalid={invalid}
                    onChange={(event) => onChange(event.target.value)}
                />
            );
            break;
        case 'select':
        case 'user':
            input = (
                <Select
                    value={value === null || value === undefined ? '' : String(value)}
                    aria-invalid={invalid}
                    onChange={(event) =>
                        onChange(
                            field.type === 'user' && event.target.value !== ''
                                ? Number(event.target.value)
                                : event.target.value,
                        )
                    }
                >
                    <option value="">None</option>
                    {field.choices.map((choice) => (
                        <option key={choice.value} value={choice.value}>
                            {choice.label}
                        </option>
                    ))}
                </Select>
            );
            break;
        default:
            input = (
                <Input
                    type={{ number: 'number', date: 'date', url: 'url' }[field.type as string] ?? 'text'}
                    step={field.type === 'number' ? 'any' : undefined}
                    inputMode={field.type === 'number' ? 'decimal' : undefined}
                    placeholder={field.type === 'url' ? 'https://' : undefined}
                    value={String(value ?? '')}
                    aria-invalid={invalid}
                    onChange={(event) => onChange(event.target.value)}
                />
            );
    }

    return (
        <Field label={label} error={error} hint={hint}>
            {input}
        </Field>
    );
}

/** Every field's input, for a create form that sends custom_fields with the record. */
export function CustomFieldInputs({
    fields,
    values,
    onChange,
    errors,
}: {
    fields: CustomFieldDefinition[];
    values: CustomValues;
    onChange: (values: CustomValues) => void;
    errors: Record<string, string | undefined>;
}) {
    return (
        <>
            {fields.map((field) => (
                <CustomFieldInput
                    key={field.key}
                    field={field}
                    value={values[field.key]}
                    error={errors[`custom_fields.${field.key}`]}
                    onChange={(value) => onChange({ ...values, [field.key]: value })}
                />
            ))}
        </>
    );
}

/** The custom fields block on a staff record page, which edits in place. */
export function CustomFieldsPanel({
    panel,
    title = 'Custom fields',
    className,
}: {
    panel: CustomFieldPanel;
    title?: string;
    className?: string;
}) {
    const [editing, setEditing] = useState(false);
    const form = useForm<{ custom_fields: CustomValues }>({ custom_fields: panel.values });

    if (panel.fields.length === 0) return null;

    function submit(event: FormEvent) {
        event.preventDefault();
        form.put(panel.action, { preserveScroll: true, onSuccess: () => setEditing(false) });
    }

    function cancel() {
        form.setData('custom_fields', panel.values);
        form.clearErrors();
        setEditing(false);
    }

    return (
        <Panel
            title={title}
            className={className}
            actions={
                panel.can_edit &&
                !editing && (
                    <Button size="sm" variant="outline" onClick={() => setEditing(true)}>
                        Edit
                    </Button>
                )
            }
        >
            {editing ? (
                <form onSubmit={submit} className="space-y-4">
                    <CustomFieldInputs
                        fields={panel.fields}
                        values={form.data.custom_fields}
                        onChange={(values) => form.setData('custom_fields', values)}
                        errors={form.errors as Record<string, string | undefined>}
                    />
                    <div className="flex gap-2">
                        <Button type="submit" disabled={form.processing}>
                            Save
                        </Button>
                        <Button type="button" variant="ghost" onClick={cancel}>
                            Cancel
                        </Button>
                    </div>
                </form>
            ) : (
                <CustomValueList fields={panel.fields} values={panel.values} />
            )}
        </Panel>
    );
}

/** The fields a client may see, read-only, on a portal page. Nothing when none are filled. */
export function PortalCustomFields({
    panel,
    title = 'Details',
    className,
}: {
    panel?: CustomFieldPanel;
    title?: string;
    className?: string;
}) {
    if (!panel || panel.fields.length === 0) return null;

    return (
        <Panel title={title} className={className}>
            <CustomValueList fields={panel.fields} values={panel.values} />
        </Panel>
    );
}

function CustomValueList({ fields, values }: { fields: CustomFieldDefinition[]; values: CustomValues }) {
    return (
        <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
            {fields.map((field) => (
                <div key={field.key} className="min-w-0">
                    <dt className="text-muted-foreground">{field.label}</dt>
                    <dd className="text-foreground">
                        <CustomValueView field={field} value={values[field.key]} />
                    </dd>
                </div>
            ))}
        </dl>
    );
}

/** The fields a list shows as columns: those the owner marked "Show in lists". */
export function listColumns(list?: CustomFieldList) {
    const columns = list?.fields.filter((field) => field.show_in_list) ?? [];

    return {
        headers: columns.map((field) => field.label),
        cells: (id: number) =>
            columns.map((field) => (
                <Cell key={field.key}>
                    <CustomValueView field={field} value={list?.values[id]?.[field.key]} />
                </Cell>
            )),
    };
}

/** Filters and sorting by custom field, kept in the list's query string with its other filters. */
export function CustomFieldFilters({ list }: { list?: CustomFieldList }) {
    const active = list !== undefined && (Object.keys(list.filters).length > 0 || list.sort !== '');
    const [open, setOpen] = useState(active);

    if (!list || list.fields.length === 0) return null;

    const filterable = list.fields.filter((field) => field.filterable);

    function visit(filters: Record<string, string>, sort: string, direction: string) {
        const query = new URLSearchParams(
            Array.from(new URLSearchParams(window.location.search)).filter(
                ([key]) => !key.startsWith('field[') && key !== 'sort' && key !== 'direction',
            ),
        );
        for (const [key, value] of Object.entries(filters)) {
            if (value !== '') query.set(`field[${key}]`, value);
        }
        if (sort !== '') {
            query.set('sort', `field.${sort}`);
            query.set('direction', direction);
        }
        const search = query.toString();
        router.get(
            window.location.pathname + (search ? `?${search}` : ''),
            {},
            { preserveScroll: true, preserveState: true },
        );
    }

    const setFilter = (key: string, value: string) =>
        visit({ ...list.filters, [key]: value }, list.sort, list.direction);

    return (
        <>
            <Button variant="outline" size="sm" className="mb-4 sm:hidden" onClick={() => setOpen(!open)}>
                {open ? 'Hide filters' : active ? 'Filters (on)' : 'Filter and sort'}
            </Button>
            <div className={`mb-4 flex-wrap items-end gap-3 sm:flex ${open ? 'flex' : 'hidden'}`}>
                {filterable.map((field) => (
                    <label key={field.key} className="block min-w-36 flex-1 sm:max-w-52 sm:flex-none">
                        <span className="mb-1 block text-xs font-medium text-muted-foreground">{field.label}</span>
                        {field.choices.length > 0 || field.type === 'checkbox' ? (
                            <Select
                                value={list.filters[field.key] ?? ''}
                                onChange={(event) => setFilter(field.key, event.target.value)}
                            >
                                <option value="">Any</option>
                                {field.type === 'checkbox' ? (
                                    <>
                                        <option value="yes">Yes</option>
                                        <option value="no">No</option>
                                    </>
                                ) : (
                                    field.choices.map((choice) => (
                                        <option key={choice.value} value={choice.value}>
                                            {choice.label}
                                        </option>
                                    ))
                                )}
                            </Select>
                        ) : (
                            <Input
                                type="search"
                                defaultValue={list.filters[field.key] ?? ''}
                                placeholder="Contains"
                                onKeyDown={(event) => {
                                    if (event.key === 'Enter') setFilter(field.key, event.currentTarget.value);
                                }}
                                onBlur={(event) => {
                                    if (event.currentTarget.value !== (list.filters[field.key] ?? '')) {
                                        setFilter(field.key, event.currentTarget.value);
                                    }
                                }}
                            />
                        )}
                    </label>
                ))}
                <label className="block min-w-36 flex-1 sm:w-60 sm:max-w-60 sm:flex-none">
                    <span className="mb-1 block text-xs font-medium text-muted-foreground">Sort by</span>
                    <Select
                        value={list.sort === '' ? '' : `${list.sort}:${list.direction}`}
                        onChange={(event) => {
                            const [sort, direction] = event.target.value.split(':');
                            visit(list.filters, sort ?? '', direction ?? 'asc');
                        }}
                    >
                        <option value="">Default</option>
                        {list.fields.map((field) => (
                            <optgroup key={field.key} label={field.label}>
                                <option value={`${field.key}:asc`}>{field.label}, A to Z</option>
                                <option value={`${field.key}:desc`}>{field.label}, Z to A</option>
                            </optgroup>
                        ))}
                    </Select>
                </label>
                {active && (
                    <Button variant="ghost" size="sm" onClick={() => visit({}, '', 'asc')}>
                        Clear
                    </Button>
                )}
            </div>
        </>
    );
}
