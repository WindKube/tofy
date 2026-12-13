import { Link, useForm } from '@inertiajs/react';
import { Lock, Pencil, Plus, Upload } from 'lucide-react';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import {
    Card,
    CardAction,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
} from '@/components/ui/card';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    DialogTrigger,
} from '@/components/ui/dialog';
import { Textarea } from '@/components/ui/textarea';
import AppLayout from '@/layouts/app-layout';

interface Item {
    id: number;
    slug: string;
    name: string;
    owner_group: string;
    allowed_groups: string[];
    current_version: number;
    locked: boolean;
    description: string;
    can_request: boolean;
    can_manage: boolean;
}

export default function Index({ templates, canCreate }: { templates: Item[]; canCreate: boolean }) {
    return (
        <AppLayout
            title="Templates"
            actions={
                canCreate && (
                    <div className="flex gap-2">
                        <ImportDialog />
                        <Button asChild>
                            <Link href="/templates/create">
                                <Plus />
                                New template
                            </Link>
                        </Button>
                    </div>
                )
            }
        >
            {templates.length === 0 && (
                <p className="text-sm text-muted-foreground">No templates are available to you yet.</p>
            )}
            <div className="grid gap-4 md:grid-cols-2">
                {templates.map((t) => (
                    <Card key={t.id} data-template={t.slug}>
                        <CardHeader>
                            <CardTitle className="flex items-center gap-2">
                                {t.name}
                                {t.locked && (
                                    <Lock className="size-3.5 text-muted-foreground" aria-label="Managed as code" />
                                )}
                            </CardTitle>
                            <CardDescription>{t.description || 'No description.'}</CardDescription>
                            <CardAction>
                                <Badge variant="outline">v{t.current_version}</Badge>
                            </CardAction>
                        </CardHeader>
                        <CardContent className="flex flex-wrap gap-1.5 text-xs text-muted-foreground">
                            <span>Owner: {t.owner_group}</span>
                            <span>·</span>
                            <span>
                                {t.allowed_groups.length ? `For: ${t.allowed_groups.join(', ')}` : 'For: everyone'}
                            </span>
                        </CardContent>
                        <CardFooter className="gap-2">
                            {t.can_request && (
                                <Button asChild size="sm">
                                    <Link href={`/templates/${t.id}/requests/create`}>Request</Link>
                                </Button>
                            )}
                            {t.can_manage && (
                                <Button asChild size="sm" variant="outline">
                                    <Link href={`/templates/${t.id}/edit`}>
                                        <Pencil />
                                        Edit
                                    </Link>
                                </Button>
                            )}
                        </CardFooter>
                    </Card>
                ))}
            </div>
        </AppLayout>
    );
}

function ImportDialog() {
    const form = useForm({ yaml: '' });
    return (
        <Dialog>
            <DialogTrigger asChild>
                <Button variant="outline">
                    <Upload />
                    Import YAML
                </Button>
            </DialogTrigger>
            <DialogContent>
                <DialogHeader>
                    <DialogTitle>Import a template</DialogTitle>
                    <DialogDescription>
                        Paste an exported template. A matching slug gets a new version; set locked: true to manage it
                        only as code.
                    </DialogDescription>
                </DialogHeader>
                <Textarea
                    rows={14}
                    className="font-mono text-xs"
                    value={form.data.yaml}
                    onChange={(e) => form.setData('yaml', e.target.value)}
                />
                {Object.values(form.errors).length > 0 && (
                    <p className="text-sm text-destructive">{Object.values(form.errors).join(' ')}</p>
                )}
                <DialogFooter>
                    <Button onClick={() => form.post('/templates/import')} disabled={form.processing}>
                        Import
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
