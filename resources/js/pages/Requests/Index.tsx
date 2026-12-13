import { router } from '@inertiajs/react';

import { RequestsTable } from '@/components/requests-table';
import { Card, CardContent } from '@/components/ui/card';
import { NativeSelect } from '@/components/ui/native-select';
import AppLayout from '@/layouts/app-layout';
import type { RequestView } from '@/types';

const states = ['', 'pending', 'pr_open', 'active', 'removal_pr_open', 'removed', 'cancelled', 'failed'];

export default function Index({ requests, filters }: { requests: RequestView[]; filters: { state: string } }) {
    return (
        <AppLayout
            title="Requests"
            actions={
                <NativeSelect
                    className="w-48"
                    value={filters.state}
                    onChange={(e) =>
                        router.get('/requests', e.target.value ? { state: e.target.value } : {}, {
                            preserveState: true,
                        })
                    }
                >
                    {states.map((s) => (
                        <option key={s} value={s}>
                            {s === '' ? 'All states' : s.replaceAll('_', ' ')}
                        </option>
                    ))}
                </NativeSelect>
            }
        >
            <Card>
                <CardContent>
                    <RequestsTable requests={requests} showRequester empty="No requests match." />
                </CardContent>
            </Card>
        </AppLayout>
    );
}
