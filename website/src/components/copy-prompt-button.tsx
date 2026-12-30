type CopyPromptButtonProps = {
    copied: boolean;
    label: string;
    copiedLabel: string;
    className: string;
    onCopy: () => void;
};

export function CopyPromptButton({ copied, label, copiedLabel, className, onCopy }: CopyPromptButtonProps) {
    return (
        <button type="button" className={className} onClick={onCopy}>
            <span aria-live="polite">{copied ? copiedLabel : label}</span>
        </button>
    );
}
