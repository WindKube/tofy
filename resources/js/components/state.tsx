import { Badge } from '@/components/ui/badge';
import type { RequestView, State } from '@/types';

const labels: Record<
    State,
    { text: string; variant: 'info' | 'success' | 'warning' | 'muted' | 'destructive' | 'secondary' }
> = {
    pending: { text: 'Pending', variant: 'secondary' },
    pr_open: { text: 'PR open', variant: 'info' },
    active: { text: 'Active', variant: 'success' },
    removal_pr_open: { text: 'Removal PR open', variant: 'warning' },
    removed: { text: 'Removed', variant: 'muted' },
    cancelled: { text: 'Cancelled', variant: 'muted' },
    failed: { text: 'Failed', variant: 'destructive' },
};

export function StateBadge({ state }: { state: State }) {
    const l = labels[state];
    return (
        <Badge variant={l.variant} data-state-badge={state}>
            {l.text}
        </Badge>
    );
}

export function Flags({ request }: { request: RequestView }) {
    return (
        <span className="inline-flex flex-wrap gap-1">
            {request.modified && (
                <Badge variant="warning" data-flag="modified">
                    Modified
                </Badge>
            )}
            {request.deleted_externally && (
                <Badge variant="destructive" data-flag="deleted">
                    Deleted externally
                </Badge>
            )}
            {request.removed_externally && <Badge variant="muted">Removed externally</Badge>}
            {request.state === 'removal_pr_open' && <Badge variant="outline">Removal pending</Badge>}
            {request.removal_overdue && <Badge variant="destructive">Removal overdue</Badge>}
        </span>
    );
}
