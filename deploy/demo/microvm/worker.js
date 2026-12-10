// A Cloudflare Worker that puts a public address in front of a Tradehall demo on a DigitalOcean
// MicroVM. A MicroVM's URL answers only requests that carry a DigitalOcean token, so the Worker adds
// one. It also keeps away the traffic that would stop the MicroVM from pausing when nobody is using
// it, because a MicroVM that never pauses costs as much as a small server. See docs/demo.md.
//
// Settings (wrangler.toml [vars] and secrets):
//   MICROVM_URL    the MicroVM's default URL, such as https://<id>.mkc1.microvm.ondigitalocean.com
//   MICROVM_TOKEN  secret: a MicroVM access token, or a team token with the microvm:access scope
//   APP_HOST       the host in the demo's APP_URL, such as demo.example.com

const bots =
    /bot|crawl|spider|slurp|monitor|uptime|blackbox|prometheus|pingdom|statuscake|headless|preview|facebookexternalhit|embedly|python-requests|go-http-client|wget|curl/i;

export default {
    async fetch(request, env) {
        const url = new URL(request.url);

        if (url.pathname === '/robots.txt') {
            return new Response('User-agent: *\nDisallow: /\n', { headers: { 'Content-Type': 'text/plain' } });
        }

        if (bots.test(request.headers.get('User-Agent') ?? '')) {
            return new Response('This demo is for people.', { status: 403 });
        }

        // An open stream counts as activity, so an idle chat tab would keep the MicroVM awake. A 204
        // tells the browser not to reconnect; the chat page still refreshes every 30 seconds.
        if (/^\/chat\/[^/]+\/updates$/.test(url.pathname)) {
            return new Response(null, { status: 204 });
        }

        const target = new URL(url.pathname + url.search, env.MICROVM_URL);
        const headers = new Headers(request.headers);
        headers.set('Authorization', `Bearer ${env.MICROVM_TOKEN}`);
        headers.set('X-Forwarded-Host', env.APP_HOST);
        headers.set('X-Forwarded-Proto', 'https');
        headers.set('X-Forwarded-For', request.headers.get('CF-Connecting-IP') ?? '');
        headers.delete('Host');

        const init = {
            method: request.method,
            headers,
            body: ['GET', 'HEAD'].includes(request.method) ? undefined : await request.arrayBuffer(),
            redirect: 'manual',
        };

        let response = await fetch(target, init);
        // A request that arrives while the MicroVM is waking can fail once; try it again.
        if (
            [502, 503, 504].includes(response.status) &&
            response.headers.get('Content-Type')?.includes('text/html') !== true
        ) {
            await new Promise((resolve) => setTimeout(resolve, 1500));
            response = await fetch(target, init);
        }

        // When testing at another address (such as workers.dev), keep redirects on that address.
        if (url.host !== env.APP_HOST) {
            const moved = {};
            for (const name of ['Location', 'X-Inertia-Location']) {
                const value = response.headers.get(name);
                const target = value && new URL(value, `https://${env.APP_HOST}`);
                if (target?.host === env.APP_HOST) {
                    target.host = url.host;
                    moved[name] = target.toString();
                }
            }
            if (Object.keys(moved).length > 0) {
                // Copied one by one: signing in sets two cookies, and both must survive the copy.
                const headers = new Headers();
                for (const [name, value] of response.headers) {
                    if (name !== 'set-cookie') headers.append(name, value);
                }
                for (const cookie of response.headers.getSetCookie()) headers.append('Set-Cookie', cookie);
                for (const [name, value] of Object.entries(moved)) headers.set(name, value);
                response = new Response(response.body, {
                    status: response.status,
                    statusText: response.statusText,
                    headers,
                });
            }
        }

        return response;
    },
};
