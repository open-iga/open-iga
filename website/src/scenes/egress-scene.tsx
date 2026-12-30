import type { EgressContent } from '../content/types.ts';
import { Box } from './box.tsx';
import { Slab } from './slab.tsx';

type EgressSceneProps = {
    scene: EgressContent['scene'];
};

export function EgressScene({ scene }: EgressSceneProps) {
    return (
        <div className="g stopg">
            <Slab className="egress-dest" style={{ '--y': '-400px', '--z': '20px' }}>
                <span className="mid">{scene.destination}</span>
            </Slab>

            <Slab className="slab--primary egress-pill pass" style={{ '--y': '-262px', '--z': '40px' }}>
                <span>
                    <b className="egress-pill-mark">✓</b> {scene.allowed}
                </span>
            </Slab>

            {/* Right to left, so a closer box is drawn over the box behind it. */}
            <Box
                style={{ '--x': '330px', '--w': '300px', '--d': '50px', '--h': '190px', '--t': '0.1s' }}
                sideClassName="egress-wall-side"
                side={<span className="mid">{scene.wallLabel}</span>}
            />

            <Box
                className="box--core"
                style={{ '--z': '118px', '--w': '360px', '--d': '50px', '--h': '72px', '--t': '0.2s' }}
                sideClassName="egress-gate-side"
                side={<span>{scene.gateLabel}</span>}
            />

            <Box
                style={{ '--x': '-330px', '--w': '300px', '--d': '50px', '--h': '190px' }}
                sideClassName="egress-wall-side"
                side={<span className="mid">{scene.wallLabel}</span>}
            />

            {scene.blocked.map((request, index) => {
                const x = index % 2 === 0 ? -330 : 330;
                const y = 120 + Math.floor(index / 2) * 96;

                return (
                    <Slab
                        key={request}
                        className="slab--error egress-pill stopd"
                        style={{ '--x': `${x}px`, '--y': `${y}px`, '--z': '40px' }}
                    >
                        <span>
                            <b className="egress-pill-mark">✕</b> {request}
                        </span>
                    </Slab>
                );
            })}

            <Slab className="egress-connector" style={{ '--y': '350px', '--z': '20px' }}>
                <div className="mid egress-connector-name">{scene.connector.name}</div>
                <div className="sub egress-connector-declared">{scene.connector.declared}</div>
            </Slab>
        </div>
    );
}
