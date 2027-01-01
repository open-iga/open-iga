import type { NextContent } from '../content/types.ts';
import type { CssVars } from './box.tsx';
import { Slab } from './slab.tsx';

type NextSceneProps = {
    scene: NextContent['scene'];
};

export function NextScene({ scene }: NextSceneProps) {
    const count = scene.layers.length;
    const stepZ = count <= 5 ? 90 : Math.max(55, Math.round(360 / (count - 1)));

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
                            {layer.detail ? <span className="next-layer-detail">{layer.detail}</span> : null}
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
        </div>
    );
}
