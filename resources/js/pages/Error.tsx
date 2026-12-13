import { Head, Link } from '@inertiajs/react';

interface Props {
    error: { status: number; message: string };
}

export default function Error({ error }: Props) {
    return (
        <div className="grid min-h-screen place-items-center px-6">
            <Head title={String(error.status)} />
            <main className="flex flex-col items-center gap-3 text-center">
                <p className="text-5xl font-semibold">{error.status}</p>
                <p className="text-muted-foreground">{error.message}</p>
                <Link href="/" className="text-sm underline underline-offset-4">
                    Back to the dashboard
                </Link>
            </main>
        </div>
    );
}
