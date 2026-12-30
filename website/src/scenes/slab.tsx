import type { ReactNode } from 'react';
import type { CssVars } from './box.tsx';

type SlabProps = {
    className?: string;
    style?: CssVars;
    children: ReactNode;
};

export function Slab({ className, style, children }: SlabProps) {
    const slabClass = className ? `it slab ${className}` : 'it slab';

    return (
        <div className={slabClass} style={style}>
            {children}
        </div>
    );
}
