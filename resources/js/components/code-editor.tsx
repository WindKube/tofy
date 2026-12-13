import CodeMirror from '@uiw/react-codemirror';

export function CodeEditor({
    value,
    onChange,
    readOnly = false,
    minHeight = '16rem',
    testId,
}: {
    value: string;
    onChange?: (value: string) => void;
    readOnly?: boolean;
    minHeight?: string;
    testId?: string;
}) {
    return (
        <div className="overflow-hidden rounded-md border text-[13px]" data-testid={testId}>
            <CodeMirror
                value={value}
                onChange={onChange}
                readOnly={readOnly}
                editable={!readOnly}
                minHeight={minHeight}
                basicSetup={{ foldGutter: false, highlightActiveLine: !readOnly }}
            />
        </div>
    );
}

export function CodeBlock({ code, testId }: { code: string; testId?: string }) {
    return (
        <pre
            data-testid={testId}
            className="max-h-[28rem] overflow-auto rounded-md border bg-zinc-950 p-3 font-mono text-xs leading-relaxed text-zinc-100"
        >
            {code}
        </pre>
    );
}
