import { useForm, usePage } from '@inertiajs/react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import { Switch } from '@/components/ui/switch';
import AppLayout from '@/layouts/app-layout';
import type { SharedProps } from '@/types';

export default function Settings({ slackEnabled }: { slackEnabled: boolean }) {
    const { auth } = usePage<SharedProps>().props;
    const form = useForm({ slack_opt_out: auth?.user.slack_opt_out ?? false });
    return (
        <AppLayout title="Settings">
            <div className="grid max-w-2xl gap-6">
                <Card>
                    <CardHeader>
                        <CardTitle>Notifications</CardTitle>
                        <CardDescription>
                            {slackEnabled
                                ? 'Tofy sends you a Slack DM when your requests are applied, revoked, drift or near expiry.'
                                : 'Slack is not configured on this Tofy installation.'}
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="flex items-center justify-between gap-4">
                        <Label htmlFor="slack">Slack direct messages</Label>
                        <Switch
                            id="slack"
                            checked={!form.data.slack_opt_out}
                            onCheckedChange={(on) => form.setData('slack_opt_out', !on)}
                            disabled={!slackEnabled}
                        />
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>Your groups</CardTitle>
                        <CardDescription>From your identity provider, refreshed at each sign-in.</CardDescription>
                    </CardHeader>
                    <CardContent className="flex flex-wrap gap-2 text-sm">
                        {(auth?.user.groups ?? []).map((g) => (
                            <span key={g} className="rounded-md bg-muted px-2 py-1 font-mono text-xs">
                                {g}
                            </span>
                        ))}
                    </CardContent>
                </Card>
                <div>
                    <Button onClick={() => form.put('/settings')} disabled={form.processing}>
                        Save
                    </Button>
                </div>
            </div>
        </AppLayout>
    );
}
