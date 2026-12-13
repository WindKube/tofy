import { Link, useForm } from '@inertiajs/react';
import { Download, Eye, Lock, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';

import { CodeBlock, CodeEditor } from '@/components/code-editor';
import { Field } from '@/components/field';
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { NativeSelect } from '@/components/ui/native-select';
import { Switch } from '@/components/ui/switch';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { Textarea } from '@/components/ui/textarea';
import AppLayout from '@/layouts/app-layout';
import { postJSON } from '@/lib/utils';
import type { Connection, Rendered, Spec, Variable, VarType } from '@/types';

interface Input {
    slug: string;
    name: string;
    owner_group: string;
    locked: boolean;
    spec: Spec;
}

interface Props {
    template: { id: number; slug: string; current_version: number; locked: boolean } | null;
    input: Input;
    connections: Connection[];
    versions: { version: number; created_at: string }[];
    isAdmin: boolean;
}

const types: VarType[] = ['string', 'number', 'bool', 'enum', 'list'];

const csv = (v: string) =>
    v
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);

export default function Edit({ template, input, connections, versions, isAdmin }: Props) {
    const form = useForm<Input>({
        ...input,
        spec: {
            ...input.spec,
            target: { ...input.spec.target, connection_id: input.spec.target.connection_id || connections[0]?.id || 0 },
        },
    });
    const spec = form.data.spec;
    const e = form.errors as Record<string, string>;
    const [file, setFile] = useState('0');
    const locked = template?.locked ?? false;

    const setSpec = (patch: Partial<Spec>) => form.setData((d) => ({ ...d, spec: { ...d.spec, ...patch } }));
    const setVar = (i: number, patch: Partial<Variable>) =>
        setSpec({ variables: spec.variables.map((v, j) => (j === i ? { ...v, ...patch } : v)) });
    const setRule = (i: number, patch: NonNullable<Variable['validation']>) =>
        setVar(i, { validation: { ...spec.variables[i].validation, ...patch } });

    const save = () => (template ? form.put(`/templates/${template.id}`) : form.post('/templates'));

    return (
        <AppLayout
            title={template ? `Edit ${input.name}` : 'New template'}
            actions={
                template && (
                    <div className="flex items-center gap-2">
                        <Badge variant="outline">v{template.current_version}</Badge>
                        <Button asChild variant="outline" size="sm">
                            <a href={`/templates/${template.id}/export`}>
                                <Download />
                                Export YAML
                            </a>
                        </Button>
                    </div>
                )
            }
        >
            {locked && (
                <Alert variant="warning" className="mb-6">
                    <Lock />
                    <AlertTitle>Managed as code</AlertTitle>
                    <AlertDescription>
                        This template has the IaC lock. Change its YAML and import it instead of editing here.
                    </AlertDescription>
                </Alert>
            )}
            <div className="grid gap-6 lg:grid-cols-[1fr_22rem]">
                <div className="grid gap-6">
                    <Card>
                        <CardHeader>
                            <CardTitle>General</CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4 sm:grid-cols-2">
                            <Field label="Name" htmlFor="name" error={e.name}>
                                <Input
                                    id="name"
                                    value={form.data.name}
                                    onChange={(ev) => form.setData('name', ev.target.value)}
                                />
                            </Field>
                            <Field label="Slug" htmlFor="slug" error={e.slug} help="Stable ID used in YAML imports.">
                                <Input
                                    id="slug"
                                    value={form.data.slug}
                                    disabled={!!template}
                                    onChange={(ev) => form.setData('slug', ev.target.value)}
                                />
                            </Field>
                            <div className="sm:col-span-2">
                                <Field label="Description" htmlFor="description">
                                    <Textarea
                                        id="description"
                                        rows={2}
                                        value={spec.description}
                                        onChange={(ev) => setSpec({ description: ev.target.value })}
                                    />
                                </Field>
                            </div>
                            <Field
                                label="Owner group"
                                htmlFor="owner_group"
                                error={e.owner_group}
                                help="Members edit the template and see its requests."
                            >
                                <Input
                                    id="owner_group"
                                    value={form.data.owner_group}
                                    disabled={!isAdmin}
                                    onChange={(ev) => form.setData('owner_group', ev.target.value)}
                                />
                            </Field>
                            <Field
                                label="Who may request"
                                htmlFor="allowed_groups"
                                help="Comma-separated groups. Empty means every signed-in user."
                            >
                                <Input
                                    id="allowed_groups"
                                    defaultValue={spec.allowed_groups.join(', ')}
                                    onChange={(ev) => setSpec({ allowed_groups: csv(ev.target.value) })}
                                />
                            </Field>
                            <Field
                                label="Slack channel"
                                htmlFor="slack_channel"
                                help="Optional channel ID for the owner group's notifications."
                            >
                                <Input
                                    id="slack_channel"
                                    value={spec.slack_channel ?? ''}
                                    onChange={(ev) => setSpec({ slack_channel: ev.target.value })}
                                />
                            </Field>
                            {isAdmin && (
                                <div className="flex items-center gap-3 self-end pb-2">
                                    <Switch
                                        id="locked"
                                        checked={form.data.locked}
                                        onCheckedChange={(v) => form.setData('locked', v)}
                                    />
                                    <Label htmlFor="locked">IaC lock (edit only through YAML import)</Label>
                                </div>
                            )}
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>Target</CardTitle>
                            <CardDescription>
                                Where the files go. Placeholders use Go templates:{' '}
                                <code className="font-mono">{'{{ .Vars.name }}'}</code>, with lower, upper, slug, quote,
                                default, join and now. Terraform&apos;s <code className="font-mono">{'${...}'}</code> is
                                left alone.
                                {!isAdmin && ' Only admins can change the connection, repository and base branch.'}
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="grid gap-4 sm:grid-cols-3">
                            <Field label="Git connection" htmlFor="connection" error={e['spec.target.connection_id']}>
                                <NativeSelect
                                    id="connection"
                                    value={spec.target.connection_id}
                                    disabled={!isAdmin}
                                    onChange={(ev) =>
                                        setSpec({ target: { ...spec.target, connection_id: Number(ev.target.value) } })
                                    }
                                >
                                    {connections.length === 0 && (
                                        <option value={0}>No connections: add one first</option>
                                    )}
                                    {connections.map((c) => (
                                        <option key={c.id} value={c.id}>
                                            {c.name}
                                        </option>
                                    ))}
                                </NativeSelect>
                            </Field>
                            <Field label="Repository" htmlFor="repo" error={e['spec.target.repo']} help="owner/name">
                                <Input
                                    id="repo"
                                    value={spec.target.repo}
                                    disabled={!isAdmin}
                                    onChange={(ev) => setSpec({ target: { ...spec.target, repo: ev.target.value } })}
                                />
                            </Field>
                            <Field label="Base branch" htmlFor="base_branch" error={e['spec.target.base_branch']}>
                                <Input
                                    id="base_branch"
                                    value={spec.target.base_branch}
                                    disabled={!isAdmin}
                                    onChange={(ev) =>
                                        setSpec({ target: { ...spec.target, base_branch: ev.target.value } })
                                    }
                                />
                            </Field>
                            <div className="sm:col-span-3">
                                <Field
                                    label="Path pattern"
                                    htmlFor="path_pattern"
                                    error={e['spec.path_pattern']}
                                    help="Directory the request's files are written to."
                                >
                                    <Input
                                        id="path_pattern"
                                        className="font-mono"
                                        value={spec.path_pattern}
                                        onChange={(ev) => setSpec({ path_pattern: ev.target.value })}
                                    />
                                </Field>
                            </div>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>Files</CardTitle>
                            <CardDescription>{e['spec.files']}</CardDescription>
                        </CardHeader>
                        <CardContent>
                            <Tabs value={file} onValueChange={setFile}>
                                <div className="flex items-center gap-2">
                                    <TabsList>
                                        {spec.files.map((f, i) => (
                                            <TabsTrigger key={i} value={String(i)} className="font-mono text-xs">
                                                {f.name || 'untitled'}
                                            </TabsTrigger>
                                        ))}
                                    </TabsList>
                                    <Button
                                        variant="ghost"
                                        size="sm"
                                        onClick={() => {
                                            setSpec({
                                                files: [
                                                    ...spec.files,
                                                    { name: `file${spec.files.length + 1}.tf`, content: '' },
                                                ],
                                            });
                                            setFile(String(spec.files.length));
                                        }}
                                    >
                                        <Plus />
                                        Add file
                                    </Button>
                                </div>
                                {spec.files.map((f, i) => (
                                    <TabsContent key={i} value={String(i)} className="grid gap-3 pt-2">
                                        <div className="flex items-end gap-2">
                                            <div className="grow">
                                                <Field
                                                    label="File name"
                                                    htmlFor={`file-${i}`}
                                                    error={e[`spec.files.${i}.name`]}
                                                >
                                                    <Input
                                                        id={`file-${i}`}
                                                        className="font-mono"
                                                        value={f.name}
                                                        onChange={(ev) =>
                                                            setSpec({
                                                                files: spec.files.map((x, j) =>
                                                                    j === i ? { ...x, name: ev.target.value } : x,
                                                                ),
                                                            })
                                                        }
                                                    />
                                                </Field>
                                            </div>
                                            {spec.files.length > 1 && (
                                                <Button
                                                    variant="ghost"
                                                    size="icon"
                                                    aria-label="Remove file"
                                                    onClick={() => {
                                                        setSpec({ files: spec.files.filter((_, j) => j !== i) });
                                                        setFile('0');
                                                    }}
                                                >
                                                    <Trash2 />
                                                </Button>
                                            )}
                                        </div>
                                        <CodeEditor
                                            testId={`file-editor-${i}`}
                                            value={f.content}
                                            onChange={(content) =>
                                                setSpec({
                                                    files: spec.files.map((x, j) => (j === i ? { ...x, content } : x)),
                                                })
                                            }
                                        />
                                    </TabsContent>
                                ))}
                            </Tabs>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>Variables</CardTitle>
                            <CardDescription>
                                Each variable becomes a form field, validated on the server.
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="grid gap-4">
                            {spec.variables.map((v, i) => (
                                <div
                                    key={i}
                                    className="grid gap-3 rounded-lg border p-4 sm:grid-cols-4"
                                    data-variable={i}
                                >
                                    <Field label="Name" htmlFor={`var-${i}-name`} error={e[`spec.variables.${i}.name`]}>
                                        <Input
                                            id={`var-${i}-name`}
                                            className="font-mono"
                                            value={v.name}
                                            onChange={(ev) => setVar(i, { name: ev.target.value })}
                                        />
                                    </Field>
                                    <Field label="Label" htmlFor={`var-${i}-label`}>
                                        <Input
                                            id={`var-${i}-label`}
                                            value={v.label}
                                            onChange={(ev) => setVar(i, { label: ev.target.value })}
                                        />
                                    </Field>
                                    <Field label="Type" htmlFor={`var-${i}-type`} error={e[`spec.variables.${i}.type`]}>
                                        <NativeSelect
                                            id={`var-${i}-type`}
                                            value={v.type}
                                            onChange={(ev) => setVar(i, { type: ev.target.value as VarType })}
                                        >
                                            {types.map((t) => (
                                                <option key={t} value={t}>
                                                    {t}
                                                </option>
                                            ))}
                                        </NativeSelect>
                                    </Field>
                                    <Field label="Default" htmlFor={`var-${i}-default`}>
                                        <Input
                                            id={`var-${i}-default`}
                                            value={
                                                v.default === undefined || v.default === null ? '' : String(v.default)
                                            }
                                            onChange={(ev) =>
                                                setVar(i, {
                                                    default: ev.target.value === '' ? undefined : ev.target.value,
                                                })
                                            }
                                        />
                                    </Field>
                                    <div className="sm:col-span-2">
                                        <Field label="Help text" htmlFor={`var-${i}-help`}>
                                            <Input
                                                id={`var-${i}-help`}
                                                value={v.help ?? ''}
                                                onChange={(ev) => setVar(i, { help: ev.target.value })}
                                            />
                                        </Field>
                                    </div>
                                    <Field
                                        label={v.type === 'enum' ? 'Choices' : 'Allowed values'}
                                        htmlFor={`var-${i}-allowed`}
                                        help="Comma-separated"
                                    >
                                        <Input
                                            id={`var-${i}-allowed`}
                                            defaultValue={(v.validation?.allowed_values ?? []).join(', ')}
                                            onChange={(ev) => setRule(i, { allowed_values: csv(ev.target.value) })}
                                        />
                                    </Field>
                                    <Field label="Regex" htmlFor={`var-${i}-regex`}>
                                        <Input
                                            id={`var-${i}-regex`}
                                            className="font-mono"
                                            value={v.validation?.regex ?? ''}
                                            onChange={(ev) => setRule(i, { regex: ev.target.value })}
                                        />
                                    </Field>
                                    <Field label="Min" htmlFor={`var-${i}-min`} help="Value, length or item count">
                                        <Input
                                            id={`var-${i}-min`}
                                            type="number"
                                            value={v.validation?.min ?? ''}
                                            onChange={(ev) =>
                                                setRule(i, {
                                                    min: ev.target.value === '' ? null : Number(ev.target.value),
                                                })
                                            }
                                        />
                                    </Field>
                                    <Field label="Max" htmlFor={`var-${i}-max`}>
                                        <Input
                                            id={`var-${i}-max`}
                                            type="number"
                                            value={v.validation?.max ?? ''}
                                            onChange={(ev) =>
                                                setRule(i, {
                                                    max: ev.target.value === '' ? null : Number(ev.target.value),
                                                })
                                            }
                                        />
                                    </Field>
                                    <div className="flex items-center gap-2 self-end pb-2">
                                        <Switch
                                            id={`var-${i}-required`}
                                            checked={!!v.required}
                                            onCheckedChange={(on) => setVar(i, { required: on })}
                                        />
                                        <Label htmlFor={`var-${i}-required`}>Required</Label>
                                    </div>
                                    <div className="flex justify-end self-end">
                                        <Button
                                            variant="ghost"
                                            size="sm"
                                            onClick={() =>
                                                setSpec({ variables: spec.variables.filter((_, j) => j !== i) })
                                            }
                                        >
                                            <Trash2 />
                                            Remove
                                        </Button>
                                    </div>
                                </div>
                            ))}
                            <div>
                                <Button
                                    variant="outline"
                                    size="sm"
                                    onClick={() =>
                                        setSpec({
                                            variables: [
                                                ...spec.variables,
                                                { name: '', label: '', type: 'string', validation: {} },
                                            ],
                                        })
                                    }
                                >
                                    <Plus />
                                    Add variable
                                </Button>
                            </div>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>Pull request</CardTitle>
                        </CardHeader>
                        <CardContent className="grid gap-4 sm:grid-cols-2">
                            <div className="sm:col-span-2">
                                <Field label="Title" htmlFor="pr_title">
                                    <Input
                                        id="pr_title"
                                        value={spec.pull_request.title}
                                        onChange={(ev) =>
                                            setSpec({ pull_request: { ...spec.pull_request, title: ev.target.value } })
                                        }
                                    />
                                </Field>
                            </div>
                            <div className="sm:col-span-2">
                                <Field label="Body" htmlFor="pr_body">
                                    <Textarea
                                        id="pr_body"
                                        rows={3}
                                        value={spec.pull_request.body}
                                        onChange={(ev) =>
                                            setSpec({ pull_request: { ...spec.pull_request, body: ev.target.value } })
                                        }
                                    />
                                </Field>
                            </div>
                            <Field
                                label="Reviewers"
                                htmlFor="pr_reviewers"
                                help="Comma-separated users, or org/team on GitHub"
                            >
                                <Input
                                    id="pr_reviewers"
                                    defaultValue={(spec.pull_request.reviewers ?? []).join(', ')}
                                    onChange={(ev) =>
                                        setSpec({
                                            pull_request: { ...spec.pull_request, reviewers: csv(ev.target.value) },
                                        })
                                    }
                                />
                            </Field>
                            <Field label="Labels" htmlFor="pr_labels" help="Comma-separated">
                                <Input
                                    id="pr_labels"
                                    defaultValue={(spec.pull_request.labels ?? []).join(', ')}
                                    onChange={(ev) =>
                                        setSpec({
                                            pull_request: { ...spec.pull_request, labels: csv(ev.target.value) },
                                        })
                                    }
                                />
                            </Field>
                        </CardContent>
                    </Card>

                    <Card>
                        <CardHeader>
                            <CardTitle>Expiry policy</CardTitle>
                            <CardDescription>
                                On expiry Tofy opens a PR deleting the request&apos;s files. Leave the default empty for
                                no expiry.
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="grid gap-4 sm:grid-cols-3">
                            <Field label="Default TTL (days)" htmlFor="default_ttl" error={e['spec.expiry']}>
                                <Input
                                    id="default_ttl"
                                    type="number"
                                    min={1}
                                    value={spec.expiry.default_ttl_days ?? ''}
                                    onChange={(ev) =>
                                        setSpec({
                                            expiry: {
                                                ...spec.expiry,
                                                default_ttl_days: ev.target.value ? Number(ev.target.value) : null,
                                            },
                                        })
                                    }
                                />
                            </Field>
                            <Field label="Max TTL (days)" htmlFor="max_ttl" help="Empty allows never expiring.">
                                <Input
                                    id="max_ttl"
                                    type="number"
                                    min={1}
                                    value={spec.expiry.max_ttl_days ?? ''}
                                    onChange={(ev) =>
                                        setSpec({
                                            expiry: {
                                                ...spec.expiry,
                                                max_ttl_days: ev.target.value ? Number(ev.target.value) : null,
                                            },
                                        })
                                    }
                                />
                            </Field>
                            <div className="flex items-center gap-2 self-end pb-2">
                                <Switch
                                    id="extendable"
                                    checked={spec.expiry.extendable}
                                    onCheckedChange={(on) => setSpec({ expiry: { ...spec.expiry, extendable: on } })}
                                />
                                <Label htmlFor="extendable">Requesters may extend</Label>
                            </div>
                        </CardContent>
                    </Card>

                    <div className="flex items-center gap-3">
                        <Button onClick={save} disabled={form.processing || locked} data-testid="save-template">
                            {template ? 'Save new version' : 'Create template'}
                        </Button>
                        <Button asChild variant="ghost">
                            <Link href="/templates">Cancel</Link>
                        </Button>
                        {Object.keys(e).length > 0 && (
                            <span className="text-sm text-destructive">Fix the highlighted fields.</span>
                        )}
                    </div>
                </div>

                <div className="grid content-start gap-6">
                    <Preview spec={spec} name={form.data.name} templateId={template?.id ?? null} />
                    {versions.length > 0 && (
                        <Card>
                            <CardHeader>
                                <CardTitle>Versions</CardTitle>
                                <CardDescription>Requests pin the version they were made from.</CardDescription>
                            </CardHeader>
                            <CardContent className="grid gap-1 text-sm">
                                {versions.map((v) => (
                                    <div key={v.version} className="flex justify-between">
                                        <span>v{v.version}</span>
                                        <span className="text-muted-foreground">
                                            {new Date(v.created_at).toLocaleString()}
                                        </span>
                                    </div>
                                ))}
                            </CardContent>
                        </Card>
                    )}
                </div>
            </div>
        </AppLayout>
    );
}

function Preview({ spec, name, templateId }: { spec: Spec; name: string; templateId: number | null }) {
    const [sample, setSample] = useState<Record<string, string>>({});
    const [result, setResult] = useState<{
        rendered: Rendered;
        errors: Record<string, string>;
        error: string | null;
    } | null>(null);
    const render = async () => {
        const vars: Record<string, unknown> = {};
        for (const v of spec.variables) {
            vars[v.name] = sample[v.name] ?? v.default ?? '';
        }
        setResult(await postJSON('/templates/preview', { spec, name, vars, template_id: templateId }));
    };
    const problems = result
        ? [
              ...Object.entries(result.errors ?? {}).map(([k, v]) => `${k}: ${v}`),
              ...(result.error ? [result.error] : []),
          ]
        : [];
    return (
        <Card className="lg:sticky lg:top-6" data-testid="template-preview">
            <CardHeader>
                <CardTitle>Preview</CardTitle>
                <CardDescription>Render with sample values before saving.</CardDescription>
            </CardHeader>
            <CardContent className="grid gap-3">
                {spec.variables.map((v) => (
                    <Field key={v.name} label={v.label || v.name} htmlFor={`sample-${v.name}`}>
                        <Input
                            id={`sample-${v.name}`}
                            placeholder={v.default ? String(v.default) : ''}
                            onChange={(ev) => setSample({ ...sample, [v.name]: ev.target.value })}
                        />
                    </Field>
                ))}
                <Button variant="outline" onClick={render}>
                    <Eye />
                    Render preview
                </Button>
                {problems.length > 0 && <p className="text-xs text-destructive">{problems.join(' ')}</p>}
                {result && problems.length === 0 && (
                    <div className="grid gap-2">
                        <p className="font-mono text-xs" data-testid="preview-path">
                            {result.rendered.base_path}
                        </p>
                        {result.rendered.files.map((f) => (
                            <div key={f.path} className="grid gap-1">
                                <p className="font-mono text-xs text-muted-foreground">{f.path}</p>
                                <CodeBlock code={f.content} />
                            </div>
                        ))}
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
