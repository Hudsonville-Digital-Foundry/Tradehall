import { useForm } from '@inertiajs/react';
import { useState } from 'react';

import { Button, ButtonLink, Checkbox, Field, Input, Panel, Select, Textarea } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

import { type Item, type Kind, type Risk, riskLabels, type Section } from './shared';

interface Props {
    template: { id: number; name: string; description: string | null; active: boolean; sections: Section[] };
    risks: Risk[];
    kinds: Kind[];
}

const kindLabels: Record<Kind, string> = { check: 'Yes or no', text: 'Text', number: 'Number' };

function move<T>(list: T[], from: number, to: number): T[] {
    if (to < 0 || to >= list.length) {
        return list;
    }
    const next = [...list];
    const [moved] = next.splice(from, 1);
    next.splice(to, 0, moved);

    return next;
}

function blankItem(): Item {
    return {
        key: '',
        prompt: '',
        help: '',
        kind: 'check',
        risk: 'medium',
        insurance: false,
        finding: '',
        recommendation: '',
    };
}

function ItemEditor({
    item,
    risks,
    kinds,
    errorPrefix,
    errors,
    onChange,
    onMove,
    onRemove,
}: {
    item: Item;
    risks: Risk[];
    kinds: Kind[];
    errorPrefix: string;
    errors: Record<string, string>;
    onChange: (item: Item) => void;
    onMove: (by: number) => void;
    onRemove: () => void;
}) {
    const [open, setOpen] = useState(item.prompt === '');
    const set = (patch: Partial<Item>) => onChange({ ...item, ...patch });

    return (
        <div className="rounded-md border p-3">
            <div className="flex items-start justify-between gap-2">
                <button type="button" className="min-w-0 text-left" onClick={() => setOpen(!open)} aria-expanded={open}>
                    <span className="block text-sm font-medium text-foreground">{item.prompt || 'New question'}</span>
                    <span className="text-xs text-muted-foreground">
                        {kindLabels[item.kind]}
                        {item.kind === 'check' && item.risk && `, ${riskLabels[item.risk].toLowerCase()} risk`}
                        {item.insurance && ', insurance'}
                    </span>
                </button>
                <div className="flex shrink-0 gap-1">
                    <Button type="button" size="sm" variant="ghost" aria-label="Move up" onClick={() => onMove(-1)}>
                        ↑
                    </Button>
                    <Button type="button" size="sm" variant="ghost" aria-label="Move down" onClick={() => onMove(1)}>
                        ↓
                    </Button>
                </div>
            </div>
            {open && (
                <div className="mt-3 space-y-3">
                    <Field label="Question" error={errors[`${errorPrefix}.prompt`]}>
                        <Input value={item.prompt} onChange={(event) => set({ prompt: event.target.value })} />
                    </Field>
                    <div className="grid gap-3 sm:grid-cols-2">
                        <Field label="Answer" error={errors[`${errorPrefix}.kind`]}>
                            <Select value={item.kind} onChange={(event) => set({ kind: event.target.value as Kind })}>
                                {kinds.map((kind) => (
                                    <option key={kind} value={kind}>
                                        {kindLabels[kind]}
                                    </option>
                                ))}
                            </Select>
                        </Field>
                        {item.kind === 'check' && (
                            <Field label="Risk when the answer is no" error={errors[`${errorPrefix}.risk`]}>
                                <Select
                                    value={item.risk ?? 'medium'}
                                    onChange={(event) => set({ risk: event.target.value as Risk })}
                                >
                                    {risks.map((risk) => (
                                        <option key={risk} value={risk}>
                                            {riskLabels[risk]}
                                        </option>
                                    ))}
                                </Select>
                            </Field>
                        )}
                    </div>
                    <Field label="Tip for the tech" hint="What to look at. Clients never see it.">
                        <Textarea rows={2} value={item.help} onChange={(event) => set({ help: event.target.value })} />
                    </Field>
                    {item.kind === 'check' && (
                        <>
                            <Field label="Finding" hint="What the report says when the answer is no or unsure.">
                                <Textarea
                                    rows={2}
                                    value={item.finding ?? ''}
                                    onChange={(event) => set({ finding: event.target.value })}
                                />
                            </Field>
                            <Field label="Recommendation">
                                <Textarea
                                    rows={2}
                                    value={item.recommendation ?? ''}
                                    onChange={(event) => set({ recommendation: event.target.value })}
                                />
                            </Field>
                            <label className="flex items-center gap-2 text-sm text-foreground">
                                <Checkbox
                                    checked={item.insurance ?? false}
                                    onChange={(event) => set({ insurance: event.target.checked })}
                                />
                                Cyber insurance applications ask about this
                            </label>
                        </>
                    )}
                    <Button type="button" size="sm" variant="ghost" className="text-destructive" onClick={onRemove}>
                        Remove question
                    </Button>
                </div>
            )}
        </div>
    );
}

export default function AssessmentTemplateForm({ template, risks, kinds }: Props) {
    const form = useForm({
        name: template.name,
        description: template.description ?? '',
        active: template.active,
        sections: template.sections,
    });
    const errors = form.errors as Record<string, string>;
    const setSections = (sections: Section[]) => form.setData('sections', sections);
    const setSection = (index: number, section: Section) =>
        setSections(form.data.sections.map((s, i) => (i === index ? section : s)));

    return (
        <SettingsLayout
            title={template.name}
            description="Questions are asked in this order. Each yes-or-no question that's answered no or unsure becomes a finding."
        >
            <form
                className="space-y-6"
                onSubmit={(event) => {
                    event.preventDefault();
                    form.put(`/settings/checkups/${template.id}`, { preserveScroll: true });
                }}
            >
                <Panel title="Checklist">
                    <div className="space-y-3">
                        <Field label="Name" error={errors.name}>
                            <Input
                                value={form.data.name}
                                onChange={(event) => form.setData('name', event.target.value)}
                            />
                        </Field>
                        <Field label="Description" error={errors.description}>
                            <Textarea
                                rows={2}
                                value={form.data.description}
                                onChange={(event) => form.setData('description', event.target.value)}
                            />
                        </Field>
                        <label className="flex items-center gap-2 text-sm text-foreground">
                            <Checkbox
                                checked={form.data.active}
                                onChange={(event) => form.setData('active', event.target.checked)}
                            />
                            Offer it for new checkups
                        </label>
                    </div>
                </Panel>
                {errors.sections && <p className="text-sm text-destructive">{errors.sections}</p>}
                {form.data.sections.map((section, s) => (
                    <Panel
                        key={s}
                        title={section.title || 'New section'}
                        description={`${section.items.length} questions`}
                        actions={
                            <div className="flex gap-1">
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="ghost"
                                    aria-label="Move section up"
                                    onClick={() => setSections(move(form.data.sections, s, s - 1))}
                                >
                                    ↑
                                </Button>
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="ghost"
                                    aria-label="Move section down"
                                    onClick={() => setSections(move(form.data.sections, s, s + 1))}
                                >
                                    ↓
                                </Button>
                            </div>
                        }
                    >
                        <div className="space-y-3">
                            <Field label="Section title" error={errors[`sections.${s}.title`]}>
                                <Input
                                    value={section.title}
                                    onChange={(event) => setSection(s, { ...section, title: event.target.value })}
                                />
                            </Field>
                            {section.items.map((item, i) => (
                                <ItemEditor
                                    key={item.key || `new-${i}`}
                                    item={item}
                                    risks={risks}
                                    kinds={kinds}
                                    errorPrefix={`sections.${s}.items.${i}`}
                                    errors={errors}
                                    onChange={(changed) =>
                                        setSection(s, {
                                            ...section,
                                            items: section.items.map((it, j) => (j === i ? changed : it)),
                                        })
                                    }
                                    onMove={(by) =>
                                        setSection(s, { ...section, items: move(section.items, i, i + by) })
                                    }
                                    onRemove={() =>
                                        setSection(s, { ...section, items: section.items.filter((_, j) => j !== i) })
                                    }
                                />
                            ))}
                            <div className="flex flex-wrap gap-2">
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="outline"
                                    onClick={() =>
                                        setSection(s, { ...section, items: [...section.items, blankItem()] })
                                    }
                                >
                                    Add a question
                                </Button>
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="ghost"
                                    className="text-destructive"
                                    onClick={() => setSections(form.data.sections.filter((_, j) => j !== s))}
                                >
                                    Remove section
                                </Button>
                            </div>
                        </div>
                    </Panel>
                ))}
                <div className="sticky bottom-0 flex flex-wrap gap-2 border-t bg-background/95 py-3 backdrop-blur">
                    <Button
                        type="button"
                        variant="outline"
                        onClick={() => setSections([...form.data.sections, { title: '', items: [blankItem()] }])}
                    >
                        Add a section
                    </Button>
                    <Button type="submit" disabled={form.processing}>
                        Save checklist
                    </Button>
                    <ButtonLink variant="ghost" href="/settings/checkups">
                        Back
                    </ButtonLink>
                </div>
            </form>
        </SettingsLayout>
    );
}
