import { useEffect, useRef, useState } from 'react';
import type { WebsiteContent } from './content/types.ts';
import { CopyPromptButton } from './components/copy-prompt-button.tsx';
import { Footer } from './components/footer.tsx';
import { Header } from './components/header.tsx';
import { Section } from './components/section.tsx';
import { useJourney } from './journey/use-journey.ts';
import { CoreScene } from './scenes/core-scene.tsx';
import { DriftScene } from './scenes/drift-scene.tsx';
import { EgressScene } from './scenes/egress-scene.tsx';
import { HeroScene } from './scenes/hero-scene.tsx';
import { NextScene } from './scenes/next-scene.tsx';
import { WasmScene } from './scenes/wasm-scene.tsx';
import { WorkflowScene } from './scenes/workflow-scene.tsx';

type AppProps = {
    content: WebsiteContent;
};

type CopyTarget = 'top' | 'end';

const WIRE_INDICES = [0, 1, 2, 3, 4, 5] as const;
const STOP_INDICES = [0, 1, 2, 3, 4, 5, 6] as const;
const COPIED_DURATION_MS = 2000;

export function App({ content }: AppProps) {
    const { site, hero, core, wasm, egress, workflow, drift, next, setupPrompt } = content;
    const rootRef = useRef<HTMLDivElement>(null);
    const timerRef = useRef<number | undefined>(undefined);
    const [copiedTarget, setCopiedTarget] = useState<CopyTarget | null>(null);

    useJourney(rootRef);

    useEffect(() => {
        return () => {
            window.clearTimeout(timerRef.current);
        };
    }, []);

    async function copyPrompt(target: CopyTarget): Promise<void> {
        try {
            await navigator.clipboard.writeText(setupPrompt);
            window.clearTimeout(timerRef.current);
            setCopiedTarget(target);
            timerRef.current = window.setTimeout(() => {
                setCopiedTarget(null);
            }, COPIED_DURATION_MS);
        } catch {
            setCopiedTarget(null);
        }
    }

    return (
        <div ref={rootRef} className="page">
            <Header site={site} />

            <main className="journey">
                <div className="stage" aria-hidden="true">
                    <div className="g link">
                        <div className="ground">
                            <i />
                        </div>
                    </div>

                    {WIRE_INDICES.map((index) => (
                        <div key={index} className="g link">
                            <i>
                                <b />
                            </i>
                            <span className="spark" />
                        </div>
                    ))}

                    <div className="glide">
                        <HeroScene scene={hero.scene} />
                    </div>
                    <div className="glide">
                        <CoreScene scene={core.scene} />
                    </div>
                    <div className="glide">
                        <WasmScene scene={wasm.scene} />
                    </div>
                    <div className="glide">
                        <EgressScene scene={egress.scene} />
                    </div>
                    <div className="glide">
                        <WorkflowScene scene={workflow.scene} />
                    </div>
                    <div className="glide">
                        <DriftScene scene={drift.scene} />
                    </div>
                    <div className="glide">
                        <NextScene scene={next.scene} />
                    </div>

                    <div className="progress">
                        {STOP_INDICES.map((index) => (
                            <i key={index} />
                        ))}
                    </div>
                </div>

                <div className="stops">
                    <Section
                        id="top"
                        title={hero.title}
                        bodyHtml={hero.bodyHtml}
                        headingLevel={1}
                        copyClassName="copy--hero"
                    >
                        <div className="copy-actions">
                            <a className="btn-primary" href={hero.primaryAction.href}>
                                {hero.primaryAction.label}
                            </a>
                            <CopyPromptButton
                                copied={copiedTarget === 'top'}
                                label={site.buttons.copyPrompt}
                                copiedLabel={site.buttons.copied}
                                className="btn-secondary"
                                onCopy={() => void copyPrompt('top')}
                            />
                        </div>
                        <p className="copy-note">{hero.note}</p>
                    </Section>

                    <Section id="core" title={core.title} bodyHtml={core.bodyHtml} />
                    <Section id="wasm" title={wasm.title} bodyHtml={wasm.bodyHtml} />
                    <Section id="egress" title={egress.title} bodyHtml={egress.bodyHtml} />
                    <Section id="workflow" title={workflow.title} bodyHtml={workflow.bodyHtml} />

                    <Section id="drift" title={drift.title} bodyHtml={drift.bodyHtml}>
                        <p className="copy-note">{drift.note}</p>
                    </Section>

                    <Section id="next" title={next.title} bodyHtml={next.bodyHtml} copyClassName="copy--next">
                        <div className="pbox">
                            <pre className="prompt" aria-label={site.buttons.promptLabel}>
                                {setupPrompt}
                            </pre>
                            <CopyPromptButton
                                copied={copiedTarget === 'end'}
                                label={site.buttons.copyPrompt}
                                copiedLabel={site.buttons.copied}
                                className="btn-prompt"
                                onCopy={() => void copyPrompt('end')}
                            />
                        </div>
                        <div className="copy-actions">
                            <a className="btn-primary" href={next.primaryAction.href}>
                                {next.primaryAction.label}
                            </a>
                            <a className="btn-secondary" href={next.secondaryAction.href}>
                                {next.secondaryAction.label}
                            </a>
                        </div>
                    </Section>
                </div>
            </main>

            <Footer footer={site.footer} />
        </div>
    );
}
