import { Link, useForm, usePoll } from '@inertiajs/react';
import { AlertTriangle, ExternalLink, GitPullRequest, Trash2 } from 'lucide-react';

import { CodeBlock } from '@/components/code-editor';
import { Flags, StateBadge } from '@/components/state';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import AppLayout from '@/layouts/app-layout';
import { formatDate } from '@/lib/utils';
import type { ExpiryPolicy, RequestView } from '@/types';

interface Event {
    id: number;
    kind: string;
    from_state: string | null;
    to_state: string | null;
    message: string;
    created_at: string;
    actor?: { email: string } | null;
}

interface Props {
    request: RequestView;
    events: Event[];
    policy: ExpiryPolicy;
    ttlDays: number | null;
    latest: string | null;
    canRemove: boolean;
    canChangeExpiry: boolean;
}

export default function Show({ request: r, events, policy, ttlDays, latest, canRemove, canChangeExpiry }: Props) {
    usePoll(5000, { only: ['request', 'events', 'canRemove', 'canChangeExpiry'] });
    const removal = useForm({});
    const expiry = useForm({ ttl_days: ttlDays });
    const drift = r.drift;
    const removeLabel = r.state === 'active' ? 'Remove now' : 'Cancel request';

    return (
        <AppLayout
            title={`#${r.id} ${r.title}`}
            actions={
                canRemove && (
                    <Button
                        variant="destructive"
                        data-testid="remove-now"
                        disabled={removal.processing}
                        onClick={() => {
                            if (
                                window.confirm(
                                    r.state === 'active'
                                        ? 'Open a PR deleting these files?'
                                        : 'Close the pull request and cancel?',
                                )
                            ) {
                                removal.post(`/requests/${r.id}/removal`);
                            }
                        }}
                    >
                        <Trash2 />
                        {removeLabel}
                    </Button>
                )
            }
        >
            <div className="grid gap-6">
                <div className="flex flex-wrap items-center gap-2" data-testid="request-state">
                    <StateBadge state={r.state} />
                    <Flags request={r} />
                    <span className="text-sm text-muted-foreground">
                        {r.template_name} · requested by {r.requester_email} · {formatDate(r.created_at)}
                    </span>
                </div>

                {r.error && r.state !== 'removed' && (
                    <Alert variant="destructive" data-testid="request-error">
                        <AlertTriangle />
                        <AlertTitle>Last error</AlertTitle>
                        <AlertDescription className="font-mono text-xs">{r.error}</AlertDescription>
                    </Alert>
                )}
                {(r.modified || r.deleted_externally) && drift && (
                    <Alert variant="warning" data-testid="drift-alert">
                        <AlertTriangle />
                        <AlertTitle>
                            {r.deleted_externally ? 'Files deleted outside Tofy' : 'Files changed outside Tofy'}
                        </AlertTitle>
                        <AlertDescription>
                            <ul className="font-mono text-xs">
                                {drift.modified.map((p) => (
                                    <li key={p}>modified: {p}</li>
                                ))}
                                {drift.missing.map((p) => (
                                    <li key={p}>deleted: {p}</li>
                                ))}
                            </ul>
                            <p>
                                A removal still deletes every file Tofy created, and the removal PR says which ones
                                changed.
                            </p>
                        </AlertDescription>
                    </Alert>
                )}

                <div className="grid gap-6 lg:grid-cols-3">
                    <Card>
                        <CardHeader>
                            <CardTitle>Pull requests</CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-3 text-sm">
                            <PR label="Creation" number={r.pr_number} url={r.pr_url} testId="pr-link" />
                            <PR
                                label="Removal"
                                number={r.removal_pr_number}
                                url={r.removal_pr_url}
                                testId="removal-pr-link"
                            />
                            <p className="text-muted-foreground">
                                <span className="font-mono">{r.repo}</span> →{' '}
                                <span className="font-mono">{r.base_branch}</span>
                            </p>
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>Expiry</CardTitle>
                            <CardDescription>
                                {r.expires_at ? `Expires ${formatDate(r.expires_at)}.` : 'Never expires.'}{' '}
                                {latest ? `Latest allowed: ${formatDate(latest)}.` : ''}
                            </CardDescription>
                        </CardHeader>
                        {canChangeExpiry && (
                            <CardContent className="grid gap-2">
                                <div className="flex gap-2">
                                    <Input
                                        type="number"
                                        min={1}
                                        aria-label="TTL in days from creation"
                                        value={expiry.data.ttl_days ?? ''}
                                        placeholder="never"
                                        onChange={(ev) =>
                                            expiry.setData('ttl_days', ev.target.value ? Number(ev.target.value) : null)
                                        }
                                    />
                                    <Button
                                        variant="outline"
                                        onClick={() => expiry.put(`/requests/${r.id}/expiry`)}
                                        disabled={expiry.processing}
                                    >
                                        Update
                                    </Button>
                                </div>
                                <p className="text-xs text-muted-foreground">
                                    Days from creation.{' '}
                                    {policy.extendable ? 'Extending is allowed' : 'Only shortening is allowed'}
                                    {policy.max_ttl_days ? `, up to ${policy.max_ttl_days} days.` : '.'}
                                </p>
                                {r.state === 'removal_pr_open' && r.removal_expired && (
                                    <p className="text-xs text-muted-foreground">
                                        A new expiry in the future closes the removal PR and keeps the files.
                                    </p>
                                )}
                                {expiry.errors.ttl_days && (
                                    <p className="text-xs text-destructive">{expiry.errors.ttl_days}</p>
                                )}
                            </CardContent>
                        )}
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>Values</CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-1 text-sm">
                            {Object.entries(r.vars).map(([k, v]) => (
                                <div key={k} className="flex justify-between gap-4">
                                    <span className="text-muted-foreground">{k}</span>
                                    <span className="truncate font-mono">
                                        {Array.isArray(v) ? v.join(', ') : String(v)}
                                    </span>
                                </div>
                            ))}
                        </CardContent>
                    </Card>
                </div>

                <div className="grid gap-6 lg:grid-cols-[1fr_24rem]">
                    <Card>
                        <CardHeader>
                            <CardTitle>Files</CardTitle>
                            <CardDescription className="font-mono">{r.base_path}</CardDescription>
                        </CardHeader>
                        <CardContent>
                            <Tabs defaultValue="0">
                                <TabsList>
                                    {(r.files ?? []).map((f, i) => (
                                        <TabsTrigger key={f.path} value={String(i)} className="font-mono text-xs">
                                            {f.path.split('/').pop()}
                                        </TabsTrigger>
                                    ))}
                                </TabsList>
                                {(r.files ?? []).map((f, i) => (
                                    <TabsContent key={f.path} value={String(i)}>
                                        <CodeBlock code={f.content} />
                                    </TabsContent>
                                ))}
                            </Tabs>
                        </CardContent>
                    </Card>
                    <Card>
                        <CardHeader>
                            <CardTitle>Timeline</CardTitle>
                        </CardHeader>
                        <CardContent>
                            <ol className="relative grid gap-4 border-l pl-4" data-testid="timeline">
                                {events.map((ev) => (
                                    <li key={ev.id} className="grid gap-0.5 text-sm">
                                        <span className="absolute -left-1.5 mt-1.5 size-3 rounded-full border bg-background" />
                                        <span>{ev.message}</span>
                                        <span className="text-xs text-muted-foreground">
                                            {formatDate(ev.created_at)}
                                            {ev.actor ? ` · ${ev.actor.email}` : ''}
                                            {ev.to_state ? ` · ${ev.from_state} → ${ev.to_state}` : ''}
                                        </span>
                                    </li>
                                ))}
                            </ol>
                        </CardContent>
                    </Card>
                </div>
                <div>
                    <Link href="/requests" className="text-sm text-muted-foreground hover:underline">
                        ← All requests
                    </Link>
                </div>
            </div>
        </AppLayout>
    );
}

function PR({
    label,
    number,
    url,
    testId,
}: {
    label: string;
    number: number | null;
    url: string | null;
    testId: string;
}) {
    return (
        <div className="flex items-center justify-between">
            <span className="flex items-center gap-1.5">
                <GitPullRequest className="size-4" />
                {label}
            </span>
            {url ? (
                <a
                    href={url}
                    target="_blank"
                    rel="noreferrer"
                    className="flex items-center gap-1 font-medium hover:underline"
                    data-testid={testId}
                >
                    #{number} <ExternalLink className="size-3" />
                </a>
            ) : (
                <span className="text-muted-foreground">-</span>
            )}
        </div>
    );
}
