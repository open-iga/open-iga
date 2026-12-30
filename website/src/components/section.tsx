import type { ReactNode } from 'react';

type SectionProps = {
    id: string;
    title: string;
    bodyHtml: string;
    headingLevel?: 1 | 2;
    copyClassName?: string;
    children?: ReactNode;
};

export function Section({ id, title, bodyHtml, headingLevel = 2, copyClassName, children }: SectionProps) {
    const className = copyClassName ? `copy ${copyClassName}` : 'copy';

    return (
        <section id={id} className="stop">
            <div className="hold">
                <div className={className}>
                    {headingLevel === 1 ? <h1 className="h1">{title}</h1> : <h2 className="h2">{title}</h2>}
                    <div className="copy-body" dangerouslySetInnerHTML={{ __html: bodyHtml }} />
                    {children}
                </div>
            </div>
        </section>
    );
}
