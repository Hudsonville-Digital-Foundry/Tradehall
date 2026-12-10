import { Link, router } from '@inertiajs/react';
import { type LucideIcon, MoreHorizontal } from 'lucide-react';
import { useCallback, useId, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

import { cn } from '@/lib/utils';

import { Button } from './button';
import { Dialog } from './dialog';

/** Asks before an action runs, in a dialog instead of the browser's own confirm box. */
export interface Confirmation {
    title: string;
    description?: string;
    /** The confirm button's label, such as "Archive". Defaults to the action's label. */
    action?: string;
}

interface ActionBase {
    label: string;
    icon?: LucideIcon;
    destructive?: boolean;
    disabled?: boolean;
}

/** One item in a row's actions menu: a link, a request (post, put, delete), or a callback. */
export type MenuAction =
    | (ActionBase & { href: string; method?: undefined; newTab?: boolean })
    | (ActionBase & {
          href: string;
          method: 'post' | 'put' | 'patch' | 'delete';
          data?: Record<string, unknown>;
          confirm?: Confirmation;
      })
    | (ActionBase & { onSelect: () => void; confirm?: Confirmation });

/** Leave an item out with false, null, or undefined, such as `can_manage && {...}`. "-" draws a line. */
export type MenuItem = MenuAction | '-' | false | null | undefined | '' | 0;

/**
 * The "..." menu at the end of a table row. It opens in a layer over the page, so a table that
 * scrolls sideways doesn't clip it, and works from the keyboard: arrows move, Escape closes.
 */
export function ActionsMenu({ items, label = 'Actions' }: { items: MenuItem[]; label?: string }) {
    const shown = tidy(items);
    const [open, setOpen] = useState(false);
    const [confirming, setConfirming] = useState<MenuAction | null>(null);
    const [busy, setBusy] = useState(false);
    const trigger = useRef<HTMLButtonElement>(null);
    const menu = useRef<HTMLDivElement>(null);
    const [position, setPosition] = useState<{ top: number; left: number; up: boolean }>();
    const menuId = useId();

    const close = useCallback((focus = true) => {
        setOpen(false);
        if (focus) trigger.current?.focus();
    }, []);

    useLayoutEffect(() => {
        if (!open || !trigger.current) return;
        const place = () => {
            const box = trigger.current!.getBoundingClientRect();
            const height = menu.current?.offsetHeight ?? 0;
            const width = menu.current?.offsetWidth ?? 208;
            const up = box.bottom + height + 8 > window.innerHeight && box.top > height + 8;
            setPosition({
                top: up ? box.top - height - 4 : box.bottom + 4,
                left: Math.max(8, Math.min(box.right - width, window.innerWidth - width - 8)),
                up,
            });
        };
        place();
        requestAnimationFrame(() => {
            place();
            menu.current?.querySelector<HTMLElement>('[role="menuitem"]:not([aria-disabled="true"])')?.focus();
        });
        const onScroll = () => close(false);
        window.addEventListener('resize', onScroll);
        window.addEventListener('scroll', onScroll, true);
        const onDown = (event: MouseEvent) => {
            const target = event.target as Node;
            if (!menu.current?.contains(target) && !trigger.current?.contains(target)) close(false);
        };
        document.addEventListener('mousedown', onDown);

        return () => {
            window.removeEventListener('resize', onScroll);
            window.removeEventListener('scroll', onScroll, true);
            document.removeEventListener('mousedown', onDown);
        };
    }, [open, close]);

    if (shown.length === 0) return null;

    function onKeyDown(event: React.KeyboardEvent) {
        const options = Array.from(
            menu.current?.querySelectorAll<HTMLElement>('[role="menuitem"]:not([aria-disabled="true"])') ?? [],
        );
        const at = options.indexOf(document.activeElement as HTMLElement);
        if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
            event.preventDefault();
            const step = event.key === 'ArrowDown' ? 1 : -1;
            options[(at + step + options.length) % options.length]?.focus();
        } else if (event.key === 'Home' || event.key === 'End') {
            event.preventDefault();
            options[event.key === 'Home' ? 0 : options.length - 1]?.focus();
        } else if (event.key === 'Escape') {
            event.preventDefault();
            event.stopPropagation();
            close();
        } else if (event.key === 'Tab') {
            close(false);
        }
    }

    function run(action: MenuAction) {
        if ('onSelect' in action) {
            setConfirming(null);
            action.onSelect();
            return;
        }
        if (action.method) {
            setBusy(true);
            router.visit(action.href, {
                method: action.method,
                data: action.data as never,
                preserveScroll: true,
                preserveState: true,
                onFinish: () => {
                    setBusy(false);
                    setConfirming(null);
                },
            });
        }
    }

    function choose(action: MenuAction) {
        if (action.disabled) return;
        close(false);
        if ('confirm' in action && action.confirm) {
            setConfirming(action);
            return;
        }
        run(action);
    }

    const itemClass = (action: MenuAction) =>
        cn(
            'flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-sm outline-none select-none',
            'focus:bg-accent focus:text-accent-foreground hover:bg-accent hover:text-accent-foreground',
            action.destructive && 'text-destructive focus:text-destructive hover:text-destructive',
            action.disabled && 'pointer-events-none opacity-50',
        );

    const confirmation = confirming && 'confirm' in confirming ? confirming.confirm : undefined;

    return (
        <>
            <Button
                ref={trigger}
                variant="ghost"
                size="icon"
                className="size-8 text-muted-foreground sm:size-8"
                aria-label={label}
                aria-haspopup="menu"
                aria-expanded={open}
                aria-controls={open ? menuId : undefined}
                onClick={() => setOpen(!open)}
            >
                <MoreHorizontal aria-hidden />
            </Button>
            {open &&
                createPortal(
                    <div
                        ref={menu}
                        id={menuId}
                        role="menu"
                        aria-label={label}
                        onKeyDown={onKeyDown}
                        style={{ top: position?.top ?? -9999, left: position?.left ?? -9999 }}
                        className="fixed z-50 min-w-52 animate-pop-in rounded-md border bg-popover p-1 text-popover-foreground shadow-lg"
                    >
                        {shown.map((item, i) => {
                            if (item === '-')
                                return <div key={i} role="separator" className="-mx-1 my-1 h-px bg-border" />;
                            const Icon = item.icon;
                            const content = (
                                <>
                                    {Icon && <Icon className="size-4 shrink-0 opacity-70" aria-hidden />}
                                    {item.label}
                                </>
                            );
                            if ('href' in item && !item.method) {
                                return item.newTab ? (
                                    <a
                                        key={i}
                                        role="menuitem"
                                        tabIndex={-1}
                                        href={item.href}
                                        target="_blank"
                                        rel="noreferrer"
                                        className={itemClass(item)}
                                        onClick={() => close(false)}
                                    >
                                        {content}
                                    </a>
                                ) : (
                                    <Link
                                        key={i}
                                        role="menuitem"
                                        tabIndex={-1}
                                        href={item.href}
                                        className={itemClass(item)}
                                        aria-disabled={item.disabled || undefined}
                                        onClick={() => close(false)}
                                    >
                                        {content}
                                    </Link>
                                );
                            }

                            return (
                                <button
                                    key={i}
                                    type="button"
                                    role="menuitem"
                                    tabIndex={-1}
                                    aria-disabled={item.disabled || undefined}
                                    className={itemClass(item)}
                                    onClick={() => choose(item)}
                                >
                                    {content}
                                </button>
                            );
                        })}
                    </div>,
                    document.body,
                )}
            <Dialog
                open={confirming !== null}
                onClose={() => !busy && setConfirming(null)}
                title={confirmation?.title ?? ''}
                footer={
                    <>
                        <Button variant="outline" onClick={() => setConfirming(null)} disabled={busy}>
                            Cancel
                        </Button>
                        <Button
                            variant={confirming?.destructive ? 'destructive' : 'default'}
                            disabled={busy}
                            data-autofocus
                            onClick={() => confirming && run(confirming)}
                        >
                            {confirmation?.action ?? confirming?.label}
                        </Button>
                    </>
                }
            >
                <p className="text-sm text-muted-foreground">{confirmation?.description}</p>
            </Dialog>
        </>
    );
}

/** Drops hidden items, and lines at either end or next to another line. */
function tidy(items: MenuItem[]): (MenuAction | '-')[] {
    const out: (MenuAction | '-')[] = [];
    for (const item of items) {
        if (!item) continue;
        if (item === '-' && (out.length === 0 || out[out.length - 1] === '-')) continue;
        out.push(item);
    }
    while (out[out.length - 1] === '-') out.pop();

    return out;
}
