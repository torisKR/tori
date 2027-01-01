// Anti-forgery state manager for the desktop "Sign in with Google" relay flow.
//
// The desktop opens the community web app in the system browser; after sign-in
// the browser is navigated back to a loopback callback on this desktop with the
// minted relay token. Because that callback is a bare GET that a malicious page
// could also trigger, every flow carries an unguessable single-use `state` that
// must have been issued by begin() on THIS desktop and not yet consumed/expired.

import { randomBytes } from 'crypto';
import toriThemes from '../shared/themes/base46/themes.json' with { type: 'json' };

const STATE_TTL_MS = 10 * 60 * 1000;

export class MobileRelayOAuthFlow {
    /** state → expiry epoch ms */
    private states = new Map<string, number>();

    constructor(
        private readonly communityUrl: string,
        private readonly now: () => number = () => Date.now()
    ) {}

    /** Start a flow: issue a state and the community URL to open in the browser. */
    begin(loopbackPort: number): { state: string; url: string } {
        this.sweep();
        const state = randomBytes(16).toString('base64url');
        this.states.set(state, this.now() + STATE_TTL_MS);
        const url = `${this.communityUrl.replace(/\/+$/, '')}/connect-desktop?redirect_port=${loopbackPort}&state=${state}`;
        return { state, url };
    }

    /** Validate + consume a state (single-use). Returns false if unknown/expired. */
    consume(state: string): boolean {
        this.sweep();
        const expiry = this.states.get(state);
        if (expiry === undefined) return false;
        this.states.delete(state);
        return expiry >= this.now();
    }

    private sweep(): void {
        const t = this.now();
        for (const [state, expiry] of this.states) {
            if (expiry < t) this.states.delete(state);
        }
    }
}

/** A relay token is a JWT — reject anything that isn't three dot-separated parts. */
export function looksLikeRelayToken(token: unknown): token is string {
    return typeof token === 'string' && token.split('.').length === 3 && token.length > 20;
}

export function escapeHtml(text: string): string {
    return text.replace(/[&<>"']/g, ch => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[ch] as string);
}

/**
 * Browser result page after the existing loopback callback. It uses original
 * Tori colors and local system fonts, and does not load former brand/font
 * assets from a third-party host. Keep the input contract unchanged.
 */
export function renderRelayCallbackPage(input: { ok: boolean; title: string; message: string; communityUrl: string }): string {
    const l = toriThemes['tori-daybreak'].base_30;
    const d = toriThemes['tori-harbor'].base_30;
    const title = escapeHtml(input.title);
    const message = escapeHtml(input.message);
    return (
        `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` +
        `<title>${title} — Tori</title>` +
        `<style>` +
        `:root{--bg:${l.black};--fg:${l.white};--muted:${l.grey_fg2};--border:${l.grey_fg2};--card:${l.darker_black}}` +
        `@media(prefers-color-scheme:dark){:root{--bg:${d.black};--fg:${d.white};--muted:${d.grey_fg2};--border:${d.grey_fg2};--card:${d.black2}}}` +
        `html,body{height:100%}body{margin:0;display:flex;align-items:center;justify-content:center;background:var(--bg);color:var(--fg);` +
        `font:17px/1.6 system-ui,sans-serif;-webkit-font-smoothing:antialiased}` +
        `main{text-align:center;max-width:26rem;padding:2rem 1.5rem;background:var(--card);border:1px solid var(--border);border-radius:16px;margin:1rem}` +
        `h1{margin:0 0 .5rem;font:600 2rem/1.2 system-ui,sans-serif;letter-spacing:.02em}` +
        `p{margin:0;color:var(--muted)}` +
        `.hint{margin-top:2rem;font-size:.9rem}` +
        `</style></head><body><main>` +
        `<h1>${title}</h1><p>${message}</p>` +
        (input.ok ? `<p class="hint">You can close this tab.</p>` : '') +
        `</main></body></html>`
    );
}
