import type { CSSProperties, ReactNode } from 'react';

export type CssVars = CSSProperties & Record<`--${string}`, string | number>;

type BoxProps = {
    className?: string;
    style?: CssVars;
    top?: ReactNode;
    side?: ReactNode;
    topClassName?: string;
    sideClassName?: string;
};

export function Box({ className, style, top, side, topClassName, sideClassName }: BoxProps) {
    const boxClass = className ? `it box ${className}` : 'it box';
    const topClass = topClassName ? `t ${topClassName}` : 't';
    const sideClass = sideClassName ? `s ${sideClassName}` : 's';

    return (
        <div className={boxClass} style={style}>
            {top ? <div className={topClass}>{top}</div> : <i className="t" />}
            {side ? <div className={sideClass}>{side}</div> : <i className="s" />}
            <i className="w" />
            <i className="e" />
        </div>
    );
}
