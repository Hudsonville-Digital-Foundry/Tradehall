// Copies the repository's docs/*.md into Starlight's content folder, so docs/ stays the one
// place the docs are written. Each file's first "# Heading" becomes its title, links to other
// docs become site links, and links to other repository files point at GitHub.
import { cp, mkdir, readdir, readFile, rm, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const source = path.resolve(here, '../../docs');
const target = path.resolve(here, '../src/content/docs/docs');
const repo = 'https://github.com/Hudsonville-Digital-Foundry/Tradehall/blob/main/';

const generated = '<!-- generated from docs/ -->';

// The logo files in brand/ are served by the site too, so the brand guidelines page can show
// them and link to them for download.
const brandSource = path.resolve(here, '../../brand');
const brandTarget = path.resolve(here, '../public/brand');
const base = (process.env.BASE_PATH || '/').replace(/\/?$/, '/');
await rm(brandTarget, { recursive: true, force: true });
for (const part of ['svg', 'png', 'preview.png']) {
    await cp(path.join(brandSource, part), path.join(brandTarget, part), { recursive: true });
}

// Runs fn on the text between fenced blocks and inline code, leaving code as written.
function outsideCode(text, fn) {
    return text
        .split(/(```[\s\S]*?```|`[^`\n]*`)/)
        .map((part, i) => (i % 2 ? part : fn(part)))
        .join('');
}

const files = (await readdir(source)).filter((f) => f.endsWith('.md'));
const slugs = new Set(files.map((f) => f.replace(/\.md$/, '')));

await mkdir(target, { recursive: true });
for (const f of await readdir(target)) {
    if (f.endsWith('.md')) {
        const text = await readFile(path.join(target, f), 'utf8');
        if (text.includes(generated)) await rm(path.join(target, f));
    }
}

for (const file of files) {
    const slug = file.replace(/\.md$/, '');
    let text = await readFile(path.join(source, file), 'utf8');

    const heading = text.match(/^# (.+)$/m);
    if (!heading) throw new Error(`docs/${file} has no "# Heading" to use as its title`);
    text = text.replace(heading[0], '').trimStart();

    const intro = text.split(/\n\s*\n/)[0].replace(/\s+/g, ' ').trim();
    const description = intro.startsWith('#') || intro.startsWith('|') || intro.startsWith('`') ? '' : intro;

    text = outsideCode(text, (prose) => prose.replace(/\]\(([^)\s]+)\)/g, (match, href) => {
        if (/^(https?:|mailto:|#)/.test(href)) return match;
        if (/^\.\.\/brand\/[^/]+/.test(href)) return `](${base}${href.slice(3)})`;
        const [file, hash = ''] = href.split('#');
        const name = path.posix.basename(file).replace(/\.md$/, '');
        if (file.endsWith('.md') && slugs.has(name) && !file.includes('..')) {
            return `](../${name}/${hash ? '#' + hash : ''})`;
        }
        return `](${repo}${path.posix.normalize(path.posix.join('docs', file))}${hash ? '#' + hash : ''})`;
    }));

    const frontmatter = ['---', `title: ${JSON.stringify(heading[1].trim())}`];
    if (description) frontmatter.push(`description: ${JSON.stringify(description.replace(/[`*]/g, ''))}`);
    frontmatter.push(
        `editUrl: ${JSON.stringify(`https://github.com/Hudsonville-Digital-Foundry/Tradehall/edit/main/docs/${file}`)}`,
        '---',
        generated,
        '',
    );

    await writeFile(path.join(target, `${slug}.md`), frontmatter.join('\n') + text);
}

console.log(`Synced ${files.length} docs from docs/`);
