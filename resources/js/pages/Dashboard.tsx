import { Link, router } from '@inertiajs/react';
import { Bell, Plus } from 'lucide-react';

import { RequestsTable } from '@/components/requests-table';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import AppLayout from '@/layouts/app-layout';
import type { RequestView } from '@/types';

interface InboxItem {
    id: number;
    request_id: number;
    kind: string;
    message: string;
}

export default function Dashboard({
    requests,
    expiring,
    inbox,
}: {
    requests: RequestView[];
    expiring: RequestView[];
    inbox: InboxItem[];
}) {
    const live = requests.filter((r) => !['removed', 'cancelled'].includes(r.state)).length;
    const flagged = requests.filter((r) => r.modified || r.deleted_externally).length;
    return (
        <AppLayout
            title="Dashboard"
            actions={
                <Button asChild>
                    <Link href="/templates">
                        <Plus />
                        New request
                    </Link>
                </Button>
            }
        >
            <div className="grid gap-6">
                {inbox.length > 0 && (
                    <Card className="border-amber-300 bg-amber-50/60" data-testid="inbox">
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                <Bell className="size-4" /> Reminders
                            </CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-2">
                            {inbox.map((item) => (
                                <div key={item.id} className="flex items-center justify-between gap-4 text-sm">
                                    <Link href={`/requests/${item.request_id}`} className="hover:underline">
                                        {item.message}
                                    </Link>
                                    <Button
                                        variant="ghost"
                                        size="sm"
                                        onClick={() =>
                                            router.post(`/inbox/${item.id}/read`, {}, { preserveScroll: true })
                                        }
                                    >
                                        Dismiss
                                    </Button>
                                </div>
                            ))}
                        </CardContent>
                    </Card>
                )}
                <div className="grid gap-4 sm:grid-cols-3">
                    <Stat label="Your requests" value={requests.length} />
                    <Stat label="Open or active" value={live} />
                    <Stat label="Changed outside Tofy" value={flagged} />
                </div>
                <Card>
                    <CardHeader>
                        <CardTitle>Expiring soon</CardTitle>
                        <CardDescription>
                            Requests you can see that expire within 14 days. Tofy opens a removal PR when they do.
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <RequestsTable requests={expiring} showRequester empty="Nothing expires in the next 14 days." />
                    </CardContent>
                </Card>
                <Card>
                    <CardHeader>
                        <CardTitle>My requests</CardTitle>
                    </CardHeader>
                    <CardContent>
                        <RequestsTable
                            requests={requests}
                            empty="You have not requested anything yet. Pick a template to start."
                        />
                    </CardContent>
                </Card>
            </div>
        </AppLayout>
    );
}

function Stat({ label, value }: { label: string; value: number }) {
    return (
        <Card className="gap-1 py-4">
            <CardContent>
                <p className="text-sm text-muted-foreground">{label}</p>
                <p className="text-3xl font-semibold">{value}</p>
            </CardContent>
        </Card>
    );
}
