export type State = 'pending' | 'pr_open' | 'active' | 'removal_pr_open' | 'removed' | 'cancelled' | 'failed';

export interface User {
    id: number;
    email: string;
    name: string;
    groups: string[];
    slack_opt_out: boolean;
}

export interface SharedProps {
    name: string;
    providerName: string;
    auth: { user: User; admin: boolean } | null;
    [key: string]: unknown;
}

export type VarValue = string | number | boolean | string[] | null;

export type VarType = 'string' | 'number' | 'bool' | 'enum' | 'list';

export interface Variable {
    name: string;
    label: string;
    help?: string;
    type: VarType;
    default?: VarValue;
    required?: boolean;
    validation?: {
        regex?: string;
        min?: number | null;
        max?: number | null;
        allowed_values?: string[];
    };
}

export interface ExpiryPolicy {
    default_ttl_days: number | null;
    max_ttl_days: number | null;
    extendable: boolean;
}

export interface Spec {
    description: string;
    allowed_groups: string[];
    target: { connection_id: number; repo: string; base_branch: string };
    path_pattern: string;
    files: { name: string; content: string }[];
    variables: Variable[];
    pull_request: { title: string; body: string; reviewers?: string[]; labels?: string[] };
    expiry: ExpiryPolicy;
    slack_channel?: string;
}

export interface Rendered {
    base_path: string;
    files: { path: string; content: string }[];
    title: string;
    body: string;
}

export interface DriftResult {
    modified: string[];
    missing: string[];
    total: number;
}

export interface RequestView {
    id: number;
    title: string;
    state: State;
    template_id: number;
    template_name: string;
    requester_email: string;
    repo: string;
    base_branch: string;
    base_path: string;
    pr_number: number | null;
    pr_url: string | null;
    removal_pr_number: number | null;
    removal_pr_url: string | null;
    removal_expired: boolean;
    modified: boolean;
    deleted_externally: boolean;
    removed_externally: boolean;
    removal_overdue: boolean;
    drift: DriftResult | null;
    expires_at: string | null;
    created_at: string;
    merged_at: string | null;
    error: string | null;
    vars: Record<string, VarValue>;
    files: { path: string; content: string; sha256: string }[] | null;
}

export interface Connection {
    id: number;
    name: string;
    provider: 'forgejo' | 'github_app' | 'github_token';
    base_url: string;
    api_url: string | null;
    app_id: number | null;
}
