import { readFileSync } from 'node:fs';
import path from 'node:path';

import { type Browser, expect, type Page } from '@playwright/test';

export const tofyURL = process.env.TOFY_URL ?? 'http://tofy:8000';
export const forgejoURL = process.env.FORGEJO_URL ?? 'http://forgejo:3000';
export const slackURL = process.env.FAKESLACK_URL ?? 'http://fakeslack:8080';
export const screenshotsDir = process.env.SCREENSHOTS_DIR ?? 'screenshots';

// Test-only Forgejo admin, created by `task e2e`.
export const FORGEJO_ADMIN = 'tofy-admin';
export const FORGEJO_PASSWORD = 'e2e-only-password-1';
export const WEBHOOK_SECRET = 'e2e-webhook-secret';
export const REPO = 'infra/terraform';

export async function waitFor(what: string, check: () => Promise<boolean>, timeout = 60_000) {
    const deadline = Date.now() + timeout;
    let last: unknown;
    while (Date.now() < deadline) {
        try {
            if (await check()) {
                return;
            }
        } catch (err) {
            last = err;
        }
        await new Promise((r) => setTimeout(r, 1000));
    }
    throw new Error(`timed out waiting for ${what}`, { cause: last });
}

export function forgejoToken(): string {
    return (JSON.parse(readFileSync('.state/forgejo.json', 'utf8')) as { token: string }).token;
}

export async function forgejo<T = any>(method: string, apiPath: string, body?: unknown): Promise<T> {
    const res = await fetch(`${forgejoURL}/api/v1${apiPath}`, {
        method,
        headers: { Authorization: `token ${forgejoToken()}`, 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (!res.ok) {
        throw new Error(`${method} ${apiPath}: ${res.status} ${await res.text()}`);
    }
    const text = await res.text();
    return (text ? JSON.parse(text) : null) as T;
}

export async function mergePR(number: number) {
    await forgejo('POST', `/repos/${REPO}/pulls/${number}/merge`, { Do: 'merge', delete_branch_after_merge: true });
}

export async function readFile(filePath: string, ref = 'main'): Promise<string | null> {
    const res = await fetch(`${forgejoURL}/api/v1/repos/${REPO}/raw/${filePath}?ref=${ref}`, {
        headers: { Authorization: `token ${forgejoToken()}` },
    });
    return res.ok ? res.text() : null;
}

export async function slackMessages(): Promise<{ channel: string; text: string }[]> {
    return (await fetch(`${slackURL}/messages`)).json();
}

export async function setClock(offsetSeconds: number) {
    const res = await fetch(`${tofyURL}/testing/clock`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ offset_seconds: offsetSeconds }),
    });
    expect(res.ok).toBeTruthy();
}

export async function signIn(browser: Browser, email: string): Promise<Page> {
    const context = await browser.newContext();
    const page = await context.newPage();
    await page.goto('/login');
    await page.getByTestId('sign-in').click();
    await page.locator('#login').fill(email);
    await page.locator('#password').fill('password');
    await page.locator('#submit-login').click();
    await expect(page.getByTestId('current-user')).toHaveText(new RegExp(email));
    return page;
}

export async function shot(page: Page, name: string) {
    await page.waitForLoadState('networkidle');
    await page.screenshot({ path: path.join(screenshotsDir, name), fullPage: true });
}

export function prNumber(href: string | null): number {
    const n = Number(href?.split('/').pop());
    expect(n).toBeGreaterThan(0);
    return n;
}
