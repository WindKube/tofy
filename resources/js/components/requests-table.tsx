import { Link } from '@inertiajs/react';

import { Flags, StateBadge } from '@/components/state';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { formatDay } from '@/lib/utils';
import type { RequestView } from '@/types';

export function RequestsTable({
    requests,
    showRequester = false,
    empty = 'No requests yet.',
}: {
    requests: RequestView[];
    showRequester?: boolean;
    empty?: string;
}) {
    if (requests.length === 0) {
        return <p className="py-6 text-center text-sm text-muted-foreground">{empty}</p>;
    }
    return (
        <Table>
            <TableHeader>
                <TableRow>
                    <TableHead>Request</TableHead>
                    <TableHead>Template</TableHead>
                    {showRequester && <TableHead>Requester</TableHead>}
                    <TableHead>State</TableHead>
                    <TableHead>Expires</TableHead>
                </TableRow>
            </TableHeader>
            <TableBody>
                {requests.map((r) => (
                    <TableRow key={r.id} data-request-row={r.id}>
                        <TableCell>
                            <Link href={`/requests/${r.id}`} className="font-medium hover:underline">
                                #{r.id} {r.title}
                            </Link>
                            <div className="font-mono text-xs text-muted-foreground">
                                {r.repo}:{r.base_path}
                            </div>
                        </TableCell>
                        <TableCell>{r.template_name}</TableCell>
                        {showRequester && <TableCell>{r.requester_email}</TableCell>}
                        <TableCell>
                            <div className="flex flex-wrap items-center gap-1">
                                <StateBadge state={r.state} />
                                <Flags request={r} />
                            </div>
                        </TableCell>
                        <TableCell className="whitespace-nowrap">{formatDay(r.expires_at)}</TableCell>
                    </TableRow>
                ))}
            </TableBody>
        </Table>
    );
}
