import { expect, type Page, test } from '@playwright/test';

import {
    forgejo,
    mergePR,
    prNumber,
    readFile,
    REPO,
    setClock,
    shot,
    signIn,
    slackMessages,
    waitFor,
    WEBHOOK_SECRET,
    forgejoToken,
} from './helpers';

test.describe.configure({ mode: 'serial' });

const mainTf = `module "replica" {
  source         = "./modules/rds-read-replica"
  identifier     = "{{ .Vars.name }}"
  source_db      = "{{ .Vars.source }}"
  instance_class = "{{ .Vars.instance_class }}"

  tags = {
    team      = "\${var.team}"
    requester = "{{ .Request.RequesterEmail }}"
  }
}
`;

const outputsTf = `output "{{ .Vars.name | slug }}_endpoint" {
  value = module.replica.endpoint
}
`;

async function typeInEditor(page: Page, testId: string, text: string) {
    const editor = page.getByTestId(testId).locator('.cm-content');
    await editor.click();
    await page.keyboard.press('ControlOrMeta+A');
    await page.keyboard.press('Delete');
    await page.keyboard.insertText(text);
}

async function requestReplica(page: Page, name: string, ttlDays?: number) {
    await page.goto('/templates');
    await page.locator('[data-template="rds-read-replica"]').getByRole('link', { name: 'Request' }).click();
    await page.locator('#var-name').fill(name);
    await page.locator('#var-source').fill('orders-db');
    await page.locator('#var-instance_class').selectOption('db.t4g.large');
    if (ttlDays !== undefined) {
        await page.locator('#ttl_days').fill(String(ttlDays));
    }
    await page.getByRole('button', { name: 'Preview' }).click();
    await expect(page.getByTestId('preview-path')).toHaveText(`rds/${name}/`);
}

async function submitAndWaitForPR(page: Page): Promise<number> {
    await page.getByRole('button', { name: 'Submit request' }).click();
    await expect(page).toHaveURL(/\/requests\/\d+$/);
    await expect(page.getByTestId('pr-link')).toBeVisible({ timeout: 60_000 });
    return prNumber(await page.getByTestId('pr-link').getAttribute('href'));
}

test('an admin connects Forgejo and creates the RDS Read Replica template', async ({ browser }) => {
    const page = await signIn(browser, 'admin@example.com');

    await page.goto('/admin/connections');
    await page.locator('#conn-name').fill('forgejo');
    await page.locator('#conn-provider').selectOption('forgejo');
    await page.locator('#conn-url').fill('http://forgejo:3000');
    await page.locator('#conn-token').fill(forgejoToken());
    await page.locator('#conn-secret').fill(WEBHOOK_SECRET);
    await page.getByRole('button', { name: 'Save connection' }).click();
    await expect(page.getByRole('cell', { name: 'forgejo', exact: true })).toBeVisible();
    const webhook = (await page.getByRole('cell', { name: /\/webhooks\/\d+/ }).textContent()) ?? '';
    const webhookPath = webhook.match(/\/webhooks\/\d+/)![0];

    await forgejo('POST', `/repos/${REPO}/hooks`, {
        type: 'forgejo',
        active: true,
        events: ['push', 'pull_request'],
        config: { url: `http://tofy:8000${webhookPath}`, content_type: 'json', secret: WEBHOOK_SECRET },
    });

    await page.goto('/templates/create');
    await page.locator('#name').fill('RDS Read Replica');
    await page.locator('#slug').fill('rds-read-replica');
    await page.locator('#description').fill('A read replica of an existing RDS instance.');
    await page.locator('#owner_group').fill('devops');
    await page.locator('#allowed_groups').fill('backend');
    await page.locator('#slack_channel').fill('C-DEVOPS');
    await page.locator('#repo').fill(REPO);
    await page.locator('#base_branch').fill('main');
    await page.locator('#path_pattern').fill('rds/{{ .Vars.name }}/');

    await page.locator('#file-0').fill('main.tf');
    await typeInEditor(page, 'file-editor-0', mainTf);
    await page.getByRole('button', { name: 'Add file' }).click();
    await page.locator('#file-1').fill('outputs.tf');
    await typeInEditor(page, 'file-editor-1', outputsTf);

    await page.locator('#var-0-label').fill('Replica name');
    await page.locator('#var-0-regex').fill('^[a-z][a-z0-9-]*$');
    await page.getByRole('button', { name: 'Add variable' }).click();
    await page.locator('#var-1-name').fill('instance_class');
    await page.locator('#var-1-label').fill('Instance class');
    await page.locator('#var-1-type').selectOption('enum');
    await page.locator('#var-1-allowed').fill('db.t4g.medium, db.t4g.large');
    await page.locator('#var-1-default').fill('db.t4g.medium');
    await page.getByRole('button', { name: 'Add variable' }).click();
    await page.locator('#var-2-name').fill('source');
    await page.locator('#var-2-label').fill('Source instance');
    await page.locator('#var-2-required').click();

    await page.locator('#pr_title').fill('Add RDS read replica {{ .Vars.name }}');
    await page.locator('#pr_labels').fill('tofy');

    await page.locator('#sample-name').fill('orders-replica');
    await page.locator('#sample-source').fill('orders-db');
    await page.getByRole('button', { name: 'Render preview' }).click();
    await expect(page.getByTestId('preview-path')).toHaveText('rds/orders-replica/');
    await expect(page.getByTestId('template-preview')).toContainText('identifier     = "orders-replica"');
    await expect(page.getByTestId('template-preview')).toContainText('team      = "${var.team}"');
    await shot(page, 'template-editor.png');

    await page.getByTestId('save-template').click();
    await expect(page.getByRole('status')).toHaveText('Template created.');
    await expect(page).toHaveURL(/\/templates\/\d+\/edit$/);
});

test('a user outside the allowed groups cannot see or request the template', async ({ browser }) => {
    const page = await signIn(browser, 'outsider@example.com');
    await page.goto('/templates');
    await expect(page.getByText('No templates are available to you yet.')).toBeVisible();
    await expect(page.locator('[data-template="rds-read-replica"]')).toHaveCount(0);
    const res = await page.goto('/templates/1/requests/create');
    expect(res?.status()).toBe(404);

    const csrf = (await page.locator('meta[name="csrf-token"]').getAttribute('content')) ?? '';
    const preview = await page.request.post('/templates/preview', {
        headers: { 'X-CSRF-TOKEN': csrf },
        data: { spec: {}, name: 'x', vars: {}, template_id: 1 },
    });
    expect(preview.status()).toBe(403);
});

test('a template owner edits the template but cannot move its target or write CI files', async ({ browser }) => {
    const page = await signIn(browser, 'owner@example.com');
    await page.goto('/templates');
    await page.locator('[data-template="rds-read-replica"]').getByRole('link', { name: 'Edit' }).click();
    await expect(page.locator('#repo')).toBeDisabled();
    await expect(page.locator('#connection')).toBeDisabled();
    await expect(page.locator('#base_branch')).toBeDisabled();

    // Bypass the disabled inputs to prove the server keeps the target.
    for (const id of ['#repo', '#base_branch']) {
        await page.locator(id).evaluate((el) => el.removeAttribute('disabled'));
    }
    await page.locator('#repo').fill('infra/secrets');
    await page.locator('#base_branch').fill('prod');
    await page.locator('#description').fill('A read replica of an existing RDS instance, owned by devops.');
    await page.getByTestId('save-template').click();
    await expect(page.getByRole('status')).toHaveText('Saved as a new version.');
    await page.reload();
    await expect(page.locator('#repo')).toHaveValue(REPO);
    await expect(page.locator('#base_branch')).toHaveValue('main');
    await expect(page.locator('#description')).toHaveValue(/owned by devops/);

    await page.locator('#path_pattern').fill('.github/workflows/');
    await page.getByTestId('save-template').click();
    await expect(page.getByText('holds CI configuration')).toBeVisible();
});

test('a requester gets a PR, it merges, drift is flagged, and Remove now deletes the files', async ({ browser }) => {
    const page = await signIn(browser, 'dev@example.com');
    await fetch(`${process.env.FAKESLACK_URL ?? 'http://fakeslack:8080'}/messages`, { method: 'DELETE' });

    await requestReplica(page, 'orders-replica');
    await expect(page.getByTestId('request-preview')).toContainText('instance_class = "db.t4g.large"');
    await shot(page, 'request-form.png');
    const pr = await submitAndWaitForPR(page);
    const requestURL = page.url();

    const files = await forgejo<{ filename: string }[]>('GET', `/repos/${REPO}/pulls/${pr}/files`);
    expect(files.map((f) => f.filename).sort()).toEqual([
        'rds/orders-replica/main.tf',
        'rds/orders-replica/outputs.tf',
    ]);
    const prInfo = await forgejo<{ head: { ref: string }; title: string; labels: { name: string }[] }>(
        'GET',
        `/repos/${REPO}/pulls/${pr}`,
    );
    expect(prInfo.title).toBe('Add RDS read replica orders-replica');
    expect(prInfo.labels.map((l) => l.name)).toContain('tofy');
    const rendered = await readFile('rds/orders-replica/main.tf', prInfo.head.ref);
    expect(rendered).toContain('source_db      = "orders-db"');
    expect(rendered).toContain('requester = "dev@example.com"');
    expect(rendered).toContain('team      = "${var.team}"');

    await mergePR(pr);
    await expect(page.locator('[data-state-badge="active"]')).toBeVisible({ timeout: 60_000 });

    await requestReplica(page, 'orders-replica');
    await page.getByRole('button', { name: 'Submit request' }).click();
    await expect(page.getByText(/Request #\d+ already holds these files: rds\/orders-replica\/main\.tf/)).toBeVisible();
    await page.goto(requestURL);

    await waitFor('slack messages for the merge', async () => {
        const msgs = await slackMessages();
        return (
            msgs.some((m) => m.channel === 'UDEV' && m.text.includes('applied')) &&
            msgs.some((m) => m.channel === 'C-DEVOPS' && m.text.includes('applied'))
        );
    });

    const current = await forgejo<{ sha: string }>(
        'GET',
        `/repos/${REPO}/contents/rds/orders-replica/main.tf?ref=main`,
    );
    await forgejo('PUT', `/repos/${REPO}/contents/rds/orders-replica/main.tf`, {
        branch: 'main',
        sha: current.sha,
        message: 'Bump the replica by hand',
        content: Buffer.from((rendered ?? '').replace('db.t4g.large', 'db.r6g.xlarge')).toString('base64'),
    });
    await expect(page.locator('[data-flag="modified"]')).toBeVisible({ timeout: 60_000 });
    await expect(page.getByTestId('drift-alert')).toContainText('modified: rds/orders-replica/main.tf');
    await shot(page, 'request-detail.png');

    await page.goto('/');
    await expect(page.locator('[data-flag="modified"]').first()).toBeVisible();
    await shot(page, 'dashboard.png');

    await page.goto(requestURL);
    page.once('dialog', (d) => void d.accept());
    await page.getByTestId('remove-now').click();
    await expect(page.getByTestId('removal-pr-link')).toBeVisible({ timeout: 60_000 });
    await expect(page.locator('[data-state-badge="removal_pr_open"]')).toBeVisible();
    const removal = prNumber(await page.getByTestId('removal-pr-link').getAttribute('href'));

    const removed = await forgejo<{ filename: string; status: string }[]>(
        'GET',
        `/repos/${REPO}/pulls/${removal}/files`,
    );
    expect(removed.map((f) => `${f.status} ${f.filename}`).sort()).toEqual([
        'deleted rds/orders-replica/main.tf',
        'deleted rds/orders-replica/outputs.tf',
    ]);
    const removalInfo = await forgejo<{ body: string }>('GET', `/repos/${REPO}/pulls/${removal}`);
    expect(removalInfo.body).toContain('were modified after Tofy created them');

    await mergePR(removal);
    await expect(page.locator('[data-state-badge="removed"]')).toBeVisible({ timeout: 60_000 });
    expect(await readFile('rds/orders-replica/main.tf')).toBeNull();

    await waitFor('slack messages for the removal', async () => {
        const msgs = await slackMessages();
        return (
            msgs.some((m) => m.channel === 'UDEV' && m.text.includes('revoked')) &&
            msgs.some((m) => m.channel === 'C-DEVOPS' && m.text.includes('revoked'))
        );
    });
});

test('a request never overwrites files that already exist on the base branch', async ({ browser }) => {
    await forgejo('POST', `/repos/${REPO}/contents/rds/legacy-db/main.tf`, {
        branch: 'main',
        message: 'Hand-written replica',
        content: Buffer.from('# managed by hand\n').toString('base64'),
    });
    const page = await signIn(browser, 'dev@example.com');
    await requestReplica(page, 'legacy-db');
    await page.getByRole('button', { name: 'Submit request' }).click();
    await expect(page).toHaveURL(/\/requests\/\d+$/);
    await expect(page.locator('[data-state-badge="failed"]')).toBeVisible({ timeout: 60_000 });
    await expect(page.getByTestId('request-error')).toContainText('already exist on main');
    await expect(page.getByTestId('pr-link')).toHaveCount(0);
    expect(await readFile('rds/legacy-db/main.tf')).toBe('# managed by hand\n');
});

test('cancelling an unmerged request closes its PR', async ({ browser }) => {
    const page = await signIn(browser, 'dev@example.com');
    await requestReplica(page, 'cancel-me');
    const pr = await submitAndWaitForPR(page);

    page.once('dialog', (d) => void d.accept());
    await page.getByTestId('remove-now').click();
    await expect(page.locator('[data-state-badge="cancelled"]')).toBeVisible({ timeout: 60_000 });
    const info = await forgejo<{ state: string; merged: boolean }>('GET', `/repos/${REPO}/pulls/${pr}`);
    expect(info.state).toBe('closed');
    expect(info.merged).toBe(false);
});

test('an expired request gets a removal PR, and extending the expiry withdraws it', async ({ browser }) => {
    const page = await signIn(browser, 'dev@example.com');
    await requestReplica(page, 'short-lived', 1);
    const pr = await submitAndWaitForPR(page);
    await mergePR(pr);
    await expect(page.locator('[data-state-badge="active"]')).toBeVisible({ timeout: 60_000 });

    try {
        await setClock(2 * 24 * 3600);
        await expect(page.getByTestId('removal-pr-link')).toBeVisible({ timeout: 90_000 });
        await expect(page.getByTestId('timeline')).toContainText('The request expired.');
        const expiredRemoval = prNumber(await page.getByTestId('removal-pr-link').getAttribute('href'));

        await page.getByLabel('TTL in days from creation').fill('30');
        await page.getByRole('button', { name: 'Update', exact: true }).click();
        await expect(page.locator('[data-state-badge="active"]')).toBeVisible({ timeout: 60_000 });
        await expect(page.getByTestId('removal-pr-link')).toHaveCount(0);
        const closed = await forgejo<{ state: string; merged: boolean }>(
            'GET',
            `/repos/${REPO}/pulls/${expiredRemoval}`,
        );
        expect(closed.state).toBe('closed');
        expect(closed.merged).toBe(false);
        expect(await readFile('rds/short-lived/main.tf')).not.toBeNull();

        // The scheduler sweeps every minute; the extended request must stay untouched.
        await page.waitForTimeout(65_000);
        await page.reload();
        await expect(page.locator('[data-state-badge="active"]')).toBeVisible();
        await expect(page.getByTestId('removal-pr-link')).toHaveCount(0);
    } finally {
        await setClock(0);
    }

    page.once('dialog', (d) => void d.accept());
    await page.getByTestId('remove-now').click();
    await expect(page.getByTestId('removal-pr-link')).toBeVisible({ timeout: 60_000 });
    const removal = prNumber(await page.getByTestId('removal-pr-link').getAttribute('href'));
    await mergePR(removal);
    await expect(page.locator('[data-state-badge="removed"]')).toBeVisible({ timeout: 60_000 });
});
