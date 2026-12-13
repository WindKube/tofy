import { mkdirSync, writeFileSync } from 'node:fs';

import { FORGEJO_ADMIN, FORGEJO_PASSWORD, forgejoURL, tofyURL, waitFor } from './tests/helpers';

// Seeds Forgejo (the admin user is created by `task e2e` through the forgejo CLI):
// an org, a repository with a main branch, and an API token for Tofy.
export default async function globalSetup() {
    await waitFor('tofy /up', async () => (await fetch(`${tofyURL}/up`)).ok, 120_000);
    await waitFor('forgejo', async () => (await fetch(`${forgejoURL}/api/healthz`)).ok, 120_000);

    const basic = 'Basic ' + Buffer.from(`${FORGEJO_ADMIN}:${FORGEJO_PASSWORD}`).toString('base64');
    const call = async (method: string, path: string, body?: unknown) => {
        const res = await fetch(`${forgejoURL}/api/v1${path}`, {
            method,
            headers: { Authorization: basic, 'Content-Type': 'application/json' },
            body: body === undefined ? undefined : JSON.stringify(body),
        });
        if (!res.ok && res.status !== 409 && res.status !== 422) {
            throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
        }
        return res.status === 204 ? null : res.json();
    };

    const token = (await call('POST', `/users/${FORGEJO_ADMIN}/tokens`, {
        name: `tofy-e2e-${Date.now()}`,
        scopes: ['write:repository', 'write:organization', 'write:user', 'write:issue'],
    })) as { sha1: string };
    await call('POST', '/orgs', { username: 'infra', visibility: 'public' });
    await call('POST', '/orgs/infra/repos', {
        name: 'terraform',
        auto_init: true,
        default_branch: 'main',
        readme: 'Default',
    });
    await call('POST', '/repos/infra/terraform/labels', { name: 'tofy', color: '#0ea5e9' });

    mkdirSync('.state', { recursive: true });
    writeFileSync('.state/forgejo.json', JSON.stringify({ token: token.sha1 }));
}
