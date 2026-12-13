import type { ReactNode } from 'react';

import { Label } from '@/components/ui/label';

export function Field({
    label,
    htmlFor,
    error,
    help,
    children,
}: {
    label: string;
    htmlFor?: string;
    error?: string;
    help?: ReactNode;
    children: ReactNode;
}) {
    return (
        <div className="grid gap-1.5">
            <Label htmlFor={htmlFor}>{label}</Label>
            {children}
            {help && !error && <p className="text-xs text-muted-foreground">{help}</p>}
            {error && <p className="text-xs text-destructive">{error}</p>}
        </div>
    );
}
