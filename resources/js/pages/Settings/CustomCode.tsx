import { Form, router } from '@inertiajs/react';
import { Palette } from 'lucide-react';
import { useState } from 'react';

import BrandingTabs from '@/components/BrandingTabs';
import { looksLikeTheme, PASTE_HANDOFF_KEY } from '@/components/ThemePasteDialog';
import { Button, Checkbox, Field, Panel, Textarea } from '@/components/ui';
import SettingsLayout from '@/layouts/SettingsLayout';

interface Code {
    css: string;
    head: string;
    body_end: string;
    portal_header: string;
    portal_footer: string;
    login_footer: string;
    on_staff_pages: boolean;
}

const codeClass = 'font-mono text-xs leading-relaxed';

export default function CustomCode({ code, safe_mode }: { code: Code; safe_mode: boolean }) {
    // A shadcn theme pasted as CSS would be stuck as code, so offer to read it into the theme instead.
    const [theme, setTheme] = useState(() => (looksLikeTheme(code.css) ? code.css : ''));
    return (
        <SettingsLayout title="Custom code" description="Your own HTML, CSS, and JavaScript on the pages clients see.">
            <BrandingTabs />

            <div className="mb-6 space-y-3">
                <div
                    role="note"
                    className="rounded-md border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-foreground"
                >
                    <p className="font-medium">Only add code you wrote or trust.</p>
                    <p className="mt-1 text-muted-foreground">
                        It runs in the browser of everyone who opens these pages, with their access. A script on staff
                        pages could act as any staff member, so only people with the custom code permission can change
                        it. This page never runs it, so you can always come back and fix a mistake.
                    </p>
                </div>
                {safe_mode && (
                    <div role="status" className="rounded-md border border-info/40 bg-info/10 px-4 py-3 text-sm">
                        Safe mode is on (TRADEHALL_SAFE_MODE), so none of this code runs anywhere right now.
                    </div>
                )}
            </div>

            <Form action="/settings/branding/code" method="put" className="space-y-6">
                {({ errors, processing }) => (
                    <>
                        <Panel
                            title="CSS"
                            description="Loads after the theme, so it can restyle anything. Prefer the Theme page for colours and fonts."
                        >
                            {theme && (
                                <div
                                    role="note"
                                    className="mb-4 flex animate-fade-in flex-wrap items-center gap-3 rounded-md border border-primary/30 bg-primary/5 px-4 py-3 text-sm"
                                >
                                    <Palette className="size-4 shrink-0 text-primary" aria-hidden />
                                    <p className="min-w-0 flex-1">
                                        This looks like a shadcn theme. On the Theme page its colours become settings
                                        you can edit, instead of code. Once it’s saved there, remove it from here.
                                    </p>
                                    <Button
                                        size="sm"
                                        onClick={() => {
                                            sessionStorage.setItem(PASTE_HANDOFF_KEY, theme);
                                            router.visit('/settings/branding/theme');
                                        }}
                                    >
                                        Open in the theme editor
                                    </Button>
                                </div>
                            )}
                            <Field label="Custom CSS" error={errors.css}>
                                <Textarea
                                    onChange={(event) =>
                                        setTheme(looksLikeTheme(event.target.value) ? event.target.value : '')
                                    }
                                    name="css"
                                    rows={8}
                                    defaultValue={code.css}
                                    spellCheck={false}
                                    placeholder={'[data-custom-slot="portal_header"] {\n  text-align: center;\n}'}
                                    className={codeClass}
                                />
                            </Field>
                        </Panel>

                        <Panel
                            title="Scripts and tags"
                            description="Raw HTML in the page, for analytics, chat widgets, and fonts. Scripts here run."
                        >
                            <div className="space-y-4">
                                <Field label="End of <head>" error={errors.head}>
                                    <Textarea
                                        name="head"
                                        rows={6}
                                        defaultValue={code.head}
                                        spellCheck={false}
                                        placeholder={
                                            '<script defer src="https://analytics.example.com/script.js"></script>'
                                        }
                                        className={codeClass}
                                    />
                                </Field>
                                <Field label="End of <body>" error={errors.body_end}>
                                    <Textarea
                                        name="body_end"
                                        rows={6}
                                        defaultValue={code.body_end}
                                        spellCheck={false}
                                        placeholder="<script>window.chatwootSettings = { position: 'right' };</script>"
                                        className={codeClass}
                                    />
                                </Field>
                                <label className="flex items-start gap-3 text-sm">
                                    <Checkbox
                                        name="on_staff_pages"
                                        value="true"
                                        defaultChecked={code.on_staff_pages}
                                        className="mt-0.5"
                                    />
                                    <span>
                                        <span className="block text-foreground">
                                            Also load CSS and scripts on staff pages
                                        </span>
                                        <span className="block text-muted-foreground">
                                            Off: they load on the client portal and the login pages only.
                                        </span>
                                    </span>
                                </label>
                            </div>
                        </Panel>

                        <Panel
                            title="Page sections"
                            description="Markup only, shown to clients and on the login pages. Scripts in these boxes don't run; use the boxes above."
                        >
                            <div className="space-y-4">
                                <Field label="Portal header, above each portal page" error={errors.portal_header}>
                                    <Textarea
                                        name="portal_header"
                                        rows={4}
                                        defaultValue={code.portal_header}
                                        spellCheck={false}
                                        placeholder={'<p>Holiday hours: closed Dec 25.</p>'}
                                        className={codeClass}
                                    />
                                </Field>
                                <Field label="Portal footer, below each portal page" error={errors.portal_footer}>
                                    <Textarea
                                        name="portal_footer"
                                        rows={4}
                                        defaultValue={code.portal_footer}
                                        spellCheck={false}
                                        className={codeClass}
                                    />
                                </Field>
                                <Field
                                    label="Login footer, under the login and password forms"
                                    error={errors.login_footer}
                                >
                                    <Textarea
                                        name="login_footer"
                                        rows={4}
                                        defaultValue={code.login_footer}
                                        spellCheck={false}
                                        placeholder={'<a href="https://example.com/privacy">Privacy policy</a>'}
                                        className={codeClass}
                                    />
                                </Field>
                            </div>
                        </Panel>

                        <p className="text-sm text-muted-foreground">
                            If a script breaks the site, set{' '}
                            <code className="rounded bg-muted px-1">TRADEHALL_SAFE_MODE=true</code> and restart to turn
                            all custom code off.
                        </p>

                        <Button type="submit" disabled={processing}>
                            Save custom code
                        </Button>
                    </>
                )}
            </Form>
        </SettingsLayout>
    );
}
