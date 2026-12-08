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
    // An iPhone 15 screen (393 x 852 points). The page gets the part between the status bar and the
    // home indicator, and phoneScreen() adds those, so the shot looks like a screenshot from the phone.
    phone: {
        viewport: { width: 393, height: 852 - 54 - 34 },
        deviceScaleFactor: 3,
        isMobile: true,
        hasTouch: true,
        width: 640,
        height: 1387,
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

// Adds an iOS status bar and home indicator around a phone shot, coloured to match the page's
// header and tab bar, with the time and icons in whichever of black or white reads on them.
async function phoneScreen(png) {
    const scale = 3;
    const top = 54 * scale;
    const bottom = 34 * scale;
    const { data, info } = await sharp(png).raw().toBuffer({ resolveWithObject: true });
    const pixel = (x, y) => {
        const i = (y * info.width + x) * info.channels;
        return [data[i], data[i + 1], data[i + 2]];
    };
    const css = ([r, g, b]) => `rgb(${r},${g},${b})`;
    const ink = ([r, g, b]) => (0.2126 * r + 0.7152 * g + 0.0722 * b > 140 ? '#000' : '#fff');
    const head = pixel(4, 4);
    const foot = pixel(4, info.height - 4);
    const width = info.width;
    const height = info.height + top + bottom;
    const fg = ink(head);
    const bar = `
        <svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 393 ${height / scale}">
            <rect width="393" height="54" fill="${css(head)}"/>
            <rect y="${height / scale - 34}" width="393" height="34" fill="${css(foot)}"/>
            <text x="64" y="37" text-anchor="middle" font-family="Inter, Helvetica, Arial, sans-serif" font-size="17" font-weight="600" fill="${fg}">9:41</text>
            <rect x="133.5" y="11" width="126" height="37" rx="18.5" fill="#000"/>
            <g fill="${fg}">
                <rect x="290" y="27" width="3" height="5" rx="1"/>
                <rect x="295" y="25" width="3" height="7" rx="1"/>
                <rect x="300" y="22.5" width="3" height="9.5" rx="1"/>
                <rect x="305" y="20" width="3" height="12" rx="1"/>
                <path d="M321 32.5 l-2.6-2.6 a3.7 3.7 0 0 1 5.2 0 z M315.6 27.1 l1.5 1.5 a5.6 5.6 0 0 1 7.8 0 l1.5-1.5 a7.7 7.7 0 0 0-10.8 0 z M312.8 24.3 l1.5 1.5 a9.6 9.6 0 0 1 13.4 0 l1.5-1.5 a11.7 11.7 0 0 0-16.4 0 z"/>
                <rect x="336" y="21" width="24" height="12" rx="3.5" fill="none" stroke="${fg}" stroke-opacity="0.4"/>
                <rect x="338" y="23" width="18" height="8" rx="2"/>
                <path d="M361.5 25 a2 2 0 0 1 0 4 z" fill-opacity="0.4"/>
            </g>
            <rect x="129.5" y="${height / scale - 13}" width="134" height="5" rx="2.5" fill="${ink(foot)}"/>
        </svg>`;
    return sharp({ create: { width, height, channels: 3, background: '#000' } })
        .composite([
            { input: png, top, left: 0 },
            { input: Buffer.from(bar), top: 0, left: 0 },
        ])
        .png()
        .toBuffer();
}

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
        // The welcome tour opens on first sign-in. Closing it is saved for the account, as the app does.
        // Wait first: the page saves the tour as open when it shows it.
        await page.waitForLoadState('networkidle');
        const closed = await page.evaluate(async () => {
            const res = await fetch('/tour', {
                method: 'PUT',
                headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
                body: JSON.stringify({ status: 'dismissed', step: 'welcome' }),
            });
            return res.status;
        });
        if (closed >= 400) throw new Error(`closing the welcome tour for ${user} answered ${closed}`);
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
        const png = shot.device === 'phone' ? await phoneScreen(await page.screenshot()) : await page.screenshot();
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
