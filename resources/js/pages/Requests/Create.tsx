import { useForm } from '@inertiajs/react';
import { Eye, Send } from 'lucide-react';
import { useState } from 'react';

import { CodeBlock } from '@/components/code-editor';
import { Field } from '@/components/field';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { NativeSelect } from '@/components/ui/native-select';
import { Switch } from '@/components/ui/switch';
import AppLayout from '@/layouts/app-layout';
import { formatDay, postJSON } from '@/lib/utils';
import type { ExpiryPolicy, Rendered, Variable, VarValue } from '@/types';

interface Props {
    template: {
        id: number;
        slug: string;
        name: string;
        version: number;
        description: string;
        repo: string;
        base_branch: string;
        path_pattern: string;
    };
    variables: Variable[];
    policy: ExpiryPolicy;
    now: string;
}

function initial(v: Variable): VarValue {
    if (v.default !== undefined && v.default !== null) {
        return v.type === 'bool' ? v.default === true || v.default === 'true' : v.default;
    }
    return v.type === 'bool' ? false : '';
}

export default function Create({ template, variables, policy, now }: Props) {
    const form = useForm({
        vars: Object.fromEntries(variables.map((v) => [v.name, initial(v)])) as Record<string, VarValue>,
        ttl_days: policy.default_ttl_days as number | null,
    });
    const e = form.errors as Record<string, string>;
    const [preview, setPreview] = useState<{ rendered: Rendered; errors: Record<string, string> } | null>(null);
    const setVar = (name: string, value: VarValue) =>
        form.setData((d) => ({ ...d, vars: { ...d.vars, [name]: value } }));
    const expiresAt = form.data.ttl_days
        ? new Date(new Date(now).getTime() + form.data.ttl_days * 86400000).toISOString()
        : null;
    const previewErrors = preview ? Object.entries(preview.errors ?? {}) : [];

    return (
        <AppLayout title={`Request: ${template.name}`}>
            <div className="grid gap-6 lg:grid-cols-[1fr_1fr]">
                <Card>
                    <CardHeader>
                        <CardTitle>Details</CardTitle>
                        <CardDescription>{template.description}</CardDescription>
                    </CardHeader>
                    <CardContent className="grid gap-4">
                        {variables.map((v) => (
                            <VariableField
                                key={v.name}
                                variable={v}
                                value={form.data.vars[v.name]}
                                error={e[`vars.${v.name}`]}
                                onChange={(val) => setVar(v.name, val)}
                            />
                        ))}
                        <div className="grid gap-2 rounded-lg border p-4">
                            <div className="flex items-center justify-between">
                                <Label htmlFor="ttl_days">Expires after (days)</Label>
                                {policy.max_ttl_days === null && (
                                    <div className="flex items-center gap-2 text-sm">
                                        <Switch
                                            id="never"
                                            checked={form.data.ttl_days === null}
                                            onCheckedChange={(never) =>
                                                form.setData('ttl_days', never ? null : (policy.default_ttl_days ?? 30))
                                            }
                                        />
                                        <Label htmlFor="never">Never</Label>
                                    </div>
                                )}
                            </div>
                            {form.data.ttl_days !== null && (
                                <Input
                                    id="ttl_days"
                                    type="number"
                                    min={1}
                                    max={policy.max_ttl_days ?? undefined}
                                    value={form.data.ttl_days}
                                    onChange={(ev) =>
                                        form.setData('ttl_days', ev.target.value ? Number(ev.target.value) : null)
                                    }
                                />
                            )}
                            <p className="text-xs text-muted-foreground">
                                {expiresAt ? `Expires ${formatDay(expiresAt)}. ` : 'Never expires. '}
                                {policy.max_ttl_days ? `At most ${policy.max_ttl_days} days. ` : ''}
                                {policy.extendable ? 'You can extend it later.' : 'It cannot be extended later.'}
                            </p>
                            {e.ttl_days && <p className="text-xs text-destructive">{e.ttl_days}</p>}
                        </div>
                        {e.render && <p className="text-sm text-destructive">{e.render}</p>}
                        <div className="flex gap-2">
                            <Button
                                variant="outline"
                                onClick={async () =>
                                    setPreview(
                                        await postJSON(`/templates/${template.id}/requests/preview`, {
                                            vars: form.data.vars,
                                        }),
                                    )
                                }
                            >
                                <Eye />
                                Preview
                            </Button>
                            <Button
                                onClick={() => form.post(`/templates/${template.id}/requests`)}
                                disabled={form.processing}
                            >
                                <Send />
                                Submit request
                            </Button>
                        </div>
                    </CardContent>
                </Card>
                <Card data-testid="request-preview">
                    <CardHeader>
                        <CardTitle>Preview</CardTitle>
                        <CardDescription>
                            Tofy opens a PR on <span className="font-mono">{template.repo}</span> against{' '}
                            <span className="font-mono">{template.base_branch}</span> (template v{template.version}).
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="grid gap-3">
                        {!preview && (
                            <p className="text-sm text-muted-foreground">
                                Fill the form and press Preview to see the exact files.
                            </p>
                        )}
                        {previewErrors.length > 0 && (
                            <ul className="text-sm text-destructive">
                                {previewErrors.map(([k, v]) => (
                                    <li key={k}>
                                        {k.replace(/^vars\./, '')}: {v}
                                    </li>
                                ))}
                            </ul>
                        )}
                        {preview && previewErrors.length === 0 && (
                            <>
                                <p className="text-sm">
                                    <span className="text-muted-foreground">PR title:</span> {preview.rendered.title}
                                </p>
                                <p className="text-sm">
                                    <span className="text-muted-foreground">Directory:</span>{' '}
                                    <span className="font-mono" data-testid="preview-path">
                                        {preview.rendered.base_path}
                                    </span>
                                </p>
                                {preview.rendered.files.map((f) => (
                                    <div key={f.path} className="grid gap-1">
                                        <p className="font-mono text-xs text-muted-foreground">{f.path}</p>
                                        <CodeBlock code={f.content} />
                                    </div>
                                ))}
                            </>
                        )}
                    </CardContent>
                </Card>
            </div>
        </AppLayout>
    );
}

function VariableField({
    variable: v,
    value,
    error,
    onChange,
}: {
    variable: Variable;
    value: VarValue;
    error?: string;
    onChange: (v: VarValue) => void;
}) {
    const id = `var-${v.name}`;
    const label = `${v.label || v.name}${v.required ? ' *' : ''}`;
    if (v.type === 'bool') {
        return (
            <div className="grid gap-1.5">
                <div className="flex items-center gap-2">
                    <Switch id={id} checked={value === true} onCheckedChange={onChange} />
                    <Label htmlFor={id}>{label}</Label>
                </div>
                {v.help && <p className="text-xs text-muted-foreground">{v.help}</p>}
                {error && <p className="text-xs text-destructive">{error}</p>}
            </div>
        );
    }
    return (
        <Field
            label={label}
            htmlFor={id}
            error={error}
            help={v.type === 'list' ? `${v.help ?? ''} Comma-separated.`.trim() : v.help}
        >
            {v.type === 'enum' ? (
                <NativeSelect
                    id={id}
                    value={String(value ?? '')}
                    aria-invalid={!!error}
                    onChange={(ev) => onChange(ev.target.value)}
                >
                    {!v.required && <option value="">-</option>}
                    {(v.validation?.allowed_values ?? []).map((o) => (
                        <option key={o} value={o}>
                            {o}
                        </option>
                    ))}
                </NativeSelect>
            ) : (
                <Input
                    id={id}
                    type={v.type === 'number' ? 'number' : 'text'}
                    value={Array.isArray(value) ? value.join(', ') : String(value ?? '')}
                    aria-invalid={!!error}
                    onChange={(ev) => onChange(ev.target.value)}
                />
            )}
        </Field>
    );
}
