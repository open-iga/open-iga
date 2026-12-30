import type { NextContent } from '../content/types.ts';
import type { CssVars } from './box.tsx';
import { Slab } from './slab.tsx';

type NextSceneProps = {
    scene: NextContent['scene'];
};

export function NextScene({ scene }: NextSceneProps) {
    const count = scene.layers.length;
    const stepZ = count <= 4 ? 90 : Math.max(55, Math.round(270 / (count - 1)));
    const topZ = count <= 1 ? 20 : 115 + (count - 2) * stepZ;
    const moreDelay = `${Number(Math.max(0.5, count * 0.12 + 0.02).toFixed(2))}s`;

    return (
        <div className="g stopg">
            {scene.layers.map((layer, index) => {
                const z = index === 0 ? 20 : 115 + (index - 1) * stepZ;
                const delay = `${Number((index * 0.12).toFixed(2))}s`;
                const style: CssVars = { '--y': '200px', '--z': `${z}px`, '--t': delay };
                const inner = (
                    <>
                        <span className="big">
                            {layer.name}
                            {layer.detail ? <span className="sub next-layer-detail">{layer.detail}</span> : null}
                        </span>
                        <span
                            className={
                                index === 0 ? 'next-layer-status next-layer-status--active' : 'next-layer-status'
                            }
                        >
                            {layer.status}
                        </span>
                    </>
                );

                if (index === 0) {
                    return (
                        <Slab key={layer.name} className="slab--primary next-layer" style={style}>
                            {inner}
                        </Slab>
                    );
                }

                return (
                    <div key={layer.name} className="it next-layer next-layer--future" style={style}>
                        {inner}
                    </div>
                );
            })}

            <div
                className="it face next-more"
                style={{ '--x': '55px', '--y': '48px', '--z': `${topZ - 5}px`, '--t': moreDelay } as CssVars}
            >
                <span className="next-more-dots">
                    <span className="next-more-dot" />
                    <span className="next-more-dot" />
                    <span className="next-more-dot" />
                </span>
                <span className="mid">{scene.moreLabel}</span>
            </div>
        </div>
    );
}
