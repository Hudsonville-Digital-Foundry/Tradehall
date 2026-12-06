#!/usr/bin/env node
// Rewrites Tailwind palette classes (stone, amber, red, green, sky, white, brand) in .tsx pages
// into the shadcn/ui theme tokens, so a page written before the theme editor follows the saved
// theme and dark mode. Usage: node bin/theme-tokens.mjs [files...] (defaults to every page).
import { execSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';

const map = [
    ['text-stone-900', 'text-foreground'],
    ['text-stone-800', 'text-foreground'],
    ['text-stone-700', 'text-foreground'],
    ['text-stone-600', 'text-muted-foreground'],
    ['text-stone-500', 'text-muted-foreground'],
    ['text-stone-400', 'text-muted-foreground'],
    ['text-stone-300', 'text-muted-foreground/60'],
    ['hover:text-stone-800', 'hover:text-foreground'],
    ['hover:text-stone-900', 'hover:text-foreground'],
    ['border-stone-200', 'border-border'],
    ['border-stone-100', 'border-border'],
    ['border-stone-300', 'border-input'],
    ['hover:border-stone-400', 'hover:border-ring'],
    ['file:border-stone-300', 'file:border-input'],
    ['file:bg-white', 'file:bg-background'],
    ['hover:bg-stone-50', 'hover:bg-accent'],
    ['hover:bg-stone-100', 'hover:bg-accent'],
    ['sm:bg-stone-200', 'sm:bg-border'],
    ['bg-stone-50', 'bg-muted'],
    ['bg-stone-100', 'bg-muted'],
    ['bg-white', 'bg-card'],
    ['divide-stone-100', 'divide-border'],
    ['divide-stone-200', 'divide-border'],
    ['ring-stone-200', 'ring-border'],
    ['text-amber-800', 'text-primary'],
    ['text-amber-700', 'text-primary'],
    ['hover:bg-amber-50', 'hover:bg-accent'],
    ['hover:border-amber-600', 'hover:border-primary'],
    ['border-amber-700', 'border-primary'],
    ['bg-amber-500', 'bg-primary'],
    ['border-amber-200', 'border-warning/30'],
    ['border-amber-300', 'border-warning/50'],
    ['bg-amber-50', 'bg-warning/10'],
    ['bg-amber-100', 'bg-warning/15'],
    ['text-red-600', 'text-destructive'],
    ['text-red-700', 'text-destructive'],
    ['text-red-800', 'text-destructive'],
    ['hover:text-red-700', 'hover:text-destructive'],
    ['bg-red-50', 'bg-destructive/10'],
    ['bg-red-100', 'bg-destructive/15'],
    ['border-red-200', 'border-destructive/30'],
    ['text-green-700', 'text-success'],
    ['text-green-800', 'text-success'],
    ['bg-green-50', 'bg-success/10'],
    ['bg-green-100', 'bg-success/15'],
    ['border-green-200', 'border-success/30'],
    ['border-sky-200', 'border-info/30'],
    ['border-sky-100', 'border-info/20'],
    ['bg-sky-50', 'bg-info/10'],
    ['text-sky-900', 'text-foreground'],
    ['bg-stone-900', 'bg-foreground'],
    ['bg-stone-800', 'bg-foreground'],
    ['text-stone-100', 'text-background'],
    ['text-white', 'text-background'],
    ['bg-brand', 'bg-primary'],
    ['text-brand-contrast', 'text-primary-foreground'],
    ['text-brand', 'text-primary'],
    ['border-brand', 'border-primary'],
    ['ring-brand', 'ring-ring'],
];

const files = process.argv.slice(2).length
    ? process.argv.slice(2)
    : execSync("git ls-files 'resources/js/pages/*.tsx' 'modules/*/resources/js/*.tsx'", { encoding: 'utf8' })
          .split('\n')
          .filter(Boolean);

const escape = (value) => value.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&');

for (const file of files) {
    const before = readFileSync(file, 'utf8');
    let after = before;
    for (const [from, to] of map) {
        after = after.replace(new RegExp(`(?<![\\w:/-])${escape(from)}(?![\\w/-])`, 'g'), to);
    }
    after = after.replaceAll('variant="secondary"', 'variant="outline"');
    if (after !== before) {
        writeFileSync(file, after);
        console.log(`updated ${file}`);
    }
}
