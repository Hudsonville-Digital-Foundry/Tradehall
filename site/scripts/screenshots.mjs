// Retakes the product screenshots on the home page from a running Tradehall with the demo data.
//
//   go run . migrate --force && go run . db:seed && npm run build   (in the repo root, on an empty database)
//   go run . backup:run && go run . schedule:run                    (so Backups and Monitoring have history)
//   go run .                                                        (leave it running)
//   cd site && npm run screenshots [name ...]                       (in another terminal)
//
// TRADEHALL_URL picks another address (default http://127.0.0.1:8000). It needs a Chromium that
// matches playwright-core: run `npx playwright install chromium` once, or set CHROMIUM_PATH.
// Each shot is written as WebP to src/assets/shots/, cropped to the size the page lays out.
import { mkdir } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';
import sharp from 'sharp';

const base = (process.env.TRADEHALL_URL || 'http://127.0.0.1:8000').replace(/\/$/, '');
const out = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../src/assets/shots');
const only = process.argv.slice(2);

const users = {
    owner: 'owner@tradehall.test',
    tech: 'tech@tradehall.test',
    client: 'client@tradehall.test',
};

const devices = {
    desktop: { viewport: { width: 1280, height: 800 }, deviceScaleFactor: 2, width: 1600, height: 1000 },
    phone: {
        viewport: { width: 393, height: 659 },
        deviceScaleFactor: 3,
        isMobile: true,
        hasTouch: true,
        width: 640,
        height: 1072,
    },
};

// open: the shot is taken on the first page linked from path whose address is open followed by an id.
// link: with open, take the linked page whose link text contains this instead of the first one.
const shots = [
    { name: 'dashboard', user: 'owner', path: '/' },
    { name: 'proposal', user: 'client', path: '/portal/proposals', open: '/portal/proposals/' },
    { name: 'invoice', user: 'owner', path: '/invoices', open: '/invoices/', link: 'INV-00002' },
    { name: 'ticket', user: 'owner', path: '/tickets', open: '/tickets/' },
    { name: 'project-board', user: 'owner', path: '/projects', open: '/projects/', link: 'Point-of-sale' },
    { name: 'intake-form', user: 'client', path: '/portal/forms', open: '/portal/forms/', link: 'Website discovery' },
    { name: 'chat', user: 'owner', path: '/chat', open: '/chat/' },
    { name: 'client-fields', user: 'owner', path: '/clients', open: '/clients/' },
    { name: 'automation-editor', user: 'owner', path: '/automations/create' },
    { name: 'agent', user: 'owner', path: '/agents', open: '/agents/' },
    { name: 'monitoring', user: 'owner', path: '/monitoring' },
    { name: 'domains', user: 'owner', path: '/domains' },
    { name: 'theme-dark', user: 'owner', path: '/settings/branding/theme', theme: 'dark' },
    { name: 'phone-dashboard', user: 'owner', path: '/', device: 'phone' },
    { name: 'phone-proposal', user: 'client', path: '/portal/proposals', open: '/portal/proposals/', device: 'phone' },
    { name: 'phone-ticket', user: 'client', path: '/portal/tickets', open: '/portal/tickets/', device: 'phone' },
    { name: 'phone-intake-form', user: 'client', path: '/portal/forms', open: '/portal/forms/', link: 'Website discovery', device: 'phone' },
    { name: 'phone-chat', user: 'tech', path: '/chat', open: '/chat/', device: 'phone' },
    { name: 'phone-portal-dark', user: 'client', path: '/portal', device: 'phone', theme: 'dark' },
];

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });
await mkdir(out, { recursive: true });

const sessions = new Map();
async function storageFor(user) {
    if (!sessions.has(user)) {
        const context = await browser.newContext();
        const page = await context.newPage();
        await page.goto(`${base}/login`);
        await page.fill('input[name="email"]', users[user]);
        await page.fill('input[name="password"]', 'password');
        await Promise.all([page.waitForURL((url) => !url.pathname.startsWith('/login')), page.click('button[type="submit"]')]);
        sessions.set(user, await context.storageState());
        await context.close();
    }

    return sessions.get(user);
}

let failed = 0;
for (const shot of shots.filter((s) => !only.length || only.includes(s.name))) {
    const device = devices[shot.device || 'desktop'];
    const context = await browser.newContext({
        ...device,
        colorScheme: shot.theme || 'light',
        storageState: await storageFor(shot.user),
    });
    const page = await context.newPage();
    try {
        await page.goto(base + shot.path, { waitUntil: 'networkidle' });
        if (shot.open) {
            const pattern = new RegExp(`^${shot.open}\\d+$`);
            const links = await page
                .locator(`a[href^="${shot.open}"]`)
                .evaluateAll((links) => links.map((a) => ({ href: a.getAttribute('href'), text: a.textContent })));
            const href = links.find((l) => pattern.test(l.href) && (!shot.link || l.text.includes(shot.link)))?.href;
            if (!href) throw new Error(`no link to ${shot.open}<id>${shot.link ? ` saying ${shot.link}` : ''} on ${shot.path}`);
            await page.goto(base + href, { waitUntil: 'networkidle' });
        }
        // Chat opens scrolled to the newest message, which cuts off the page header.
        await page.evaluate(() => window.scrollTo(0, 0));
        await page.waitForTimeout(300);
        const png = await page.screenshot();
        await sharp(png)
            .resize({ width: device.width })
            .extract({ left: 0, top: 0, width: device.width, height: device.height })
            .webp({ quality: 84 })
            .toFile(path.join(out, `${shot.name}.webp`));
        console.log(`${shot.name}: ${page.url().replace(base, '')}`);
    } catch (error) {
        failed++;
        console.error(`${shot.name}: ${error.message.split('\n')[0]}`);
    }
    await context.close();
}

await browser.close();
process.exitCode = failed ? 1 : 0;
