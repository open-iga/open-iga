import type { HeroContent } from '../content/types.ts';
import { Box } from './box.tsx';
import { Slab } from './slab.tsx';

type HeroSceneProps = {
    scene: HeroContent['scene'];
};

export function HeroScene({ scene }: HeroSceneProps) {
    return (
        <div className="g stopg">
            <Slab className="hero-agent" style={{ '--y': '-90px', '--z': '70px' }}>
                <div className="sub hero-agent-head">
                    <span>{scene.agentLabel}</span>
                    <span className="hero-agent-status">{scene.status}</span>
                </div>
                <div className="mid hero-agent-command">{`> ${scene.command}`}</div>
                <div className="mid hero-agent-steps">
                    {scene.steps.map((step) => (
                        <span key={step.text}>
                            {step.status === 'done' ? (
                                <span className="hero-step-mark">✓</span>
                            ) : (
                                <span className="pulse hero-step-mark">●</span>
                            )}
                            {'\u00a0 '}
                            {step.text}
                        </span>
                    ))}
                </div>
            </Slab>

            <Box
                className="box--core"
                style={{ '--x': '0px', '--y': '360px', '--w': '300px', '--d': '220px', '--h': '90px', '--t': '0.12s' }}
                top={<img className="hero-logo" src="./logo.svg" alt="" />}
            />
        </div>
    );
}
