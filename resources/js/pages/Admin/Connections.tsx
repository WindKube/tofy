import { router, useForm } from '@inertiajs/react';
import { Plus } from 'lucide-react';
import { useState } from 'react';

import { Field } from '@/components/field';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { NativeSelect } from '@/components/ui/native-select';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { Textarea } from '@/components/ui/textarea';
import AppLayout from '@/layouts/app-layout';
import type { Connection } from '@/types';

type Item = Connection & {
    has_token: boolean;
    has_private_key: boolean;
    has_webhook_secret: boolean;
    webhook_path: string;
};

const providers = {
    forgejo: 'Forgejo / Gitea (token)',
    github_app: 'GitHub App',
    github_token: 'GitHub token (local dev)',
};

export default function Connections({ connections }: { connections: Item[] }) {
    const [editing, setEditing] = useState<Item | null>(null);
    const [open, setOpen] = useState(connections.length === 0);
    return (
        <AppLayout
            title="Git connections"
            actions={
                <Button
                    onClick={() => {
                        setEditing(null);
                        setOpen(true);
                    }}
                >
                    <Plus />
                    Add connection
                </Button>
            }
        >
            <div className="grid gap-6">
                <Card>
                    <CardContent>
                        {connections.length === 0 ? (
                            <p className="py-4 text-sm text-muted-foreground">
                                No connections yet. Templates open PRs through a connection.
                            </p>
                        ) : (
                            <Table>
                                <TableHeader>
                                    <TableRow>
                                        <TableHead>Name</TableHead>
                                        <TableHead>Provider</TableHead>
                                        <TableHead>URL</TableHead>
                                        <TableHead>Webhook URL</TableHead>
                                        <TableHead />
                                    </TableRow>
                                </TableHeader>
                                <TableBody>
                                    {connections.map((c) => (
                                        <TableRow key={c.id}>
                                            <TableCell className="font-medium">{c.name}</TableCell>
                                            <TableCell>
                                                <Badge variant="secondary">{providers[c.provider]}</Badge>
                                            </TableCell>
                                            <TableCell className="font-mono text-xs">{c.base_url}</TableCell>
                                            <TableCell className="font-mono text-xs">
                                                {window.location.origin}
                                                {c.webhook_path}
                                                {!c.has_webhook_secret && (
                                                    <Badge variant="warning" className="ml-2">
                                                        no secret: webhooks off
                                                    </Badge>
                                                )}
                                            </TableCell>
                                            <TableCell className="text-right">
                                                <Button
                                                    variant="ghost"
                                                    size="sm"
                                                    onClick={() => {
                                                        setEditing(c);
                                                        setOpen(true);
                                                    }}
                                                >
                                                    Edit
                                                </Button>
                                                <Button
                                                    variant="ghost"
                                                    size="sm"
                                                    onClick={() => router.delete(`/admin/connections/${c.id}`)}
                                                >
                                                    Delete
                                                </Button>
                                            </TableCell>
                                        </TableRow>
                                    ))}
                                </TableBody>
                            </Table>
                        )}
                    </CardContent>
                </Card>
                {open && <ConnectionForm key={editing?.id ?? 'new'} editing={editing} onDone={() => setOpen(false)} />}
            </div>
        </AppLayout>
    );
}

function ConnectionForm({ editing, onDone }: { editing: Item | null; onDone: () => void }) {
    const form = useForm({
        name: editing?.name ?? '',
        provider: editing?.provider ?? 'forgejo',
        base_url: editing?.base_url ?? '',
        api_url: editing?.api_url ?? '',
        app_id: editing?.app_id ?? null,
        token: '',
        private_key: '',
        webhook_secret: '',
    });
    const submit = () => {
        const opts = { onSuccess: onDone };
        if (editing) {
            form.put(`/admin/connections/${editing.id}`, opts);
        } else {
            form.post('/admin/connections', opts);
        }
    };
    const keep = editing ? 'Leave empty to keep the stored value.' : undefined;
    return (
        <Card>
            <CardHeader>
                <CardTitle>{editing ? `Edit ${editing.name}` : 'New connection'}</CardTitle>
                <CardDescription>Secrets are encrypted with APP_KEY and never shown again.</CardDescription>
            </CardHeader>
            <CardContent className="grid gap-4 sm:grid-cols-2">
                <Field label="Name" htmlFor="conn-name" error={form.errors.name}>
                    <Input
                        id="conn-name"
                        value={form.data.name}
                        onChange={(e) => form.setData('name', e.target.value)}
                    />
                </Field>
                <Field label="Provider" htmlFor="conn-provider" error={form.errors.provider}>
                    <NativeSelect
                        id="conn-provider"
                        value={form.data.provider}
                        onChange={(e) => form.setData('provider', e.target.value as Item['provider'])}
                    >
                        {Object.entries(providers).map(([k, v]) => (
                            <option key={k} value={k}>
                                {v}
                            </option>
                        ))}
                    </NativeSelect>
                </Field>
                <Field
                    label="Base URL"
                    htmlFor="conn-url"
                    error={form.errors.base_url}
                    help="Web URL, e.g. https://github.com or https://forgejo.example.com"
                >
                    <Input
                        id="conn-url"
                        value={form.data.base_url}
                        onChange={(e) => form.setData('base_url', e.target.value)}
                    />
                </Field>
                {form.data.provider !== 'forgejo' && (
                    <Field
                        label="API URL"
                        htmlFor="conn-api"
                        help="Only for GitHub Enterprise. Defaults to https://api.github.com"
                    >
                        <Input
                            id="conn-api"
                            value={form.data.api_url}
                            onChange={(e) => form.setData('api_url', e.target.value)}
                        />
                    </Field>
                )}
                {form.data.provider === 'github_app' ? (
                    <>
                        <Field label="App ID" htmlFor="conn-app">
                            <Input
                                id="conn-app"
                                type="number"
                                value={form.data.app_id ?? ''}
                                onChange={(e) => form.setData('app_id', e.target.value ? Number(e.target.value) : null)}
                            />
                        </Field>
                        <Field label="Private key (PEM)" htmlFor="conn-key" help={keep}>
                            <Textarea
                                id="conn-key"
                                rows={4}
                                className="font-mono text-xs"
                                value={form.data.private_key}
                                onChange={(e) => form.setData('private_key', e.target.value)}
                            />
                        </Field>
                    </>
                ) : (
                    <Field label="Token" htmlFor="conn-token" help={keep}>
                        <Input
                            id="conn-token"
                            type="password"
                            value={form.data.token}
                            onChange={(e) => form.setData('token', e.target.value)}
                        />
                    </Field>
                )}
                <Field
                    label="Webhook secret"
                    htmlFor="conn-secret"
                    help={keep ?? 'Set the same secret on the repository webhook.'}
                >
                    <Input
                        id="conn-secret"
                        type="password"
                        value={form.data.webhook_secret}
                        onChange={(e) => form.setData('webhook_secret', e.target.value)}
                    />
                </Field>
                <div className="flex gap-2 sm:col-span-2">
                    <Button onClick={submit} disabled={form.processing}>
                        Save connection
                    </Button>
                    <Button variant="ghost" onClick={onDone}>
                        Cancel
                    </Button>
                </div>
            </CardContent>
        </Card>
    );
}
