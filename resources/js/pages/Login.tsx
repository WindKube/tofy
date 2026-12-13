import { Head, usePage } from '@inertiajs/react';
import { LogIn } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import type { SharedProps } from '@/types';

export default function Login() {
    const { providerName, status } = usePage<SharedProps & { status?: string }>().props;
    return (
        <div className="grid min-h-screen place-items-center bg-muted/40 px-6">
            <Head title="Sign in" />
            <Card className="w-full max-w-sm">
                <CardHeader>
                    <div className="mb-2 grid size-10 place-items-center rounded-lg bg-primary text-lg font-semibold text-primary-foreground">
                        T
                    </div>
                    <CardTitle className="text-xl">Sign in to Tofy</CardTitle>
                    <CardDescription>Self-service Terraform requests, reviewed as pull requests.</CardDescription>
                </CardHeader>
                <CardContent className="grid gap-3">
                    {status && <p className="text-sm text-destructive">{status}</p>}
                    <Button asChild className="w-full">
                        <a href="/auth/oidc/redirect" data-testid="sign-in">
                            <LogIn />
                            Continue with {providerName}
                        </a>
                    </Button>
                </CardContent>
            </Card>
        </div>
    );
}
