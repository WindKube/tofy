import { Head, Link, router, usePage } from '@inertiajs/react';
import { FileCode2, GitPullRequest, LayoutDashboard, LogOut, Plug, Settings } from 'lucide-react';
import type { ReactNode } from 'react';

import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import type { SharedProps } from '@/types';

export default function AppLayout({
    title,
    actions,
    children,
}: {
    title: string;
    actions?: ReactNode;
    children: ReactNode;
}) {
    const page = usePage<SharedProps>();
    const { auth } = page.props;
    const { toast } = page.flash as { toast?: unknown };
    const nav = [
        { href: '/', label: 'Dashboard', icon: LayoutDashboard },
        { href: '/templates', label: 'Templates', icon: FileCode2 },
        { href: '/requests', label: 'Requests', icon: GitPullRequest },
        ...(auth?.admin ? [{ href: '/admin/connections', label: 'Git connections', icon: Plug }] : []),
        { href: '/settings', label: 'Settings', icon: Settings },
    ];
    const current = page.url.split('?')[0];
    return (
        <div className="min-h-screen">
            <Head title={title} />
            <header className="border-b bg-background">
                <div className="mx-auto flex h-14 max-w-6xl items-center gap-6 px-6">
                    <Link href="/" className="flex items-center gap-2 font-semibold">
                        <span className="grid size-7 place-items-center rounded-md bg-primary text-sm text-primary-foreground">
                            T
                        </span>
                        Tofy
                    </Link>
                    <nav className="flex items-center gap-1">
                        {nav.map((item) => {
                            const active = item.href === '/' ? current === '/' : current.startsWith(item.href);
                            return (
                                <Link
                                    key={item.href}
                                    href={item.href}
                                    className={cn(
                                        'flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm text-muted-foreground hover:bg-accent hover:text-foreground',
                                        active && 'bg-accent text-foreground',
                                    )}
                                >
                                    <item.icon className="size-4" />
                                    {item.label}
                                </Link>
                            );
                        })}
                    </nav>
                    <div className="ml-auto flex items-center gap-3 text-sm">
                        {auth && (
                            <span className="text-muted-foreground" data-testid="current-user">
                                {auth.user.email}
                                {auth.admin && (
                                    <span className="ml-1 rounded bg-zinc-100 px-1.5 py-0.5 text-xs">admin</span>
                                )}
                            </span>
                        )}
                        <Button variant="ghost" size="sm" onClick={() => router.post('/logout')}>
                            <LogOut />
                            Sign out
                        </Button>
                    </div>
                </div>
            </header>
            <main className="mx-auto max-w-6xl px-6 py-8">
                <div className="mb-6 flex items-center justify-between gap-4">
                    <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
                    {actions}
                </div>
                {typeof toast === 'string' && (
                    <div
                        role="status"
                        className="mb-6 rounded-md border border-emerald-200 bg-emerald-50 px-4 py-2 text-sm text-emerald-900"
                    >
                        {toast}
                    </div>
                )}
                {children}
            </main>
        </div>
    );
}
