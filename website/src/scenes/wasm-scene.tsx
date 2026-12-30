import { Fragment } from 'react';
import type { WasmContent } from '../content/types.ts';
import { Box, type CssVars } from './box.tsx';

type WasmSceneProps = {
    scene: WasmContent['scene'];
};

export function WasmScene({ scene }: WasmSceneProps) {
    const count = scene.connectors.length;
    const step = count <= 3 ? 290 : Math.min(290, Math.round(750 / Math.max(1, count - 1)));
    const cageSize = count <= 3 ? 250 : 220;
    const baseWidth = count <= 3 ? 920 : Math.max(920, (count - 1) * step + cageSize + 90);

    return (
        <div className="g stopg">
            <Box
                className="box--core"
                style={{ '--y': '20px', '--w': `${baseWidth}px`, '--d': '430px', '--h': '70px' }}
                sideClassName="wasm-base-side"
                side={
                    <>
                        <span>{scene.coreLabel}</span>
                        <span>{scene.sandboxLabel}</span>
                    </>
                }
            />

            {scene.connectors.map((connector, index) => {
                const x = Math.round((index - (count - 1) / 2) * step);
                const delay = `${Number((index * 0.1).toFixed(2))}s`;
                const isHighlighted = index === count - 1;

                return (
                    <Fragment key={connector.name}>
                        <Box
                            className={isHighlighted ? 'box--connector-highlight' : 'box--connector'}
                            style={{
                                '--x': `${x}px`,
                                '--y': '-10px',
                                '--z': '71px',
                                '--t': delay,
                                '--w': '120px',
                                '--d': '120px',
                                '--h': '110px',
                            }}
                            top={<span className="wasm-connector-name">{connector.name}</span>}
                        />
                        <Box
                            className="box--cage"
                            style={{
                                '--x': `${x}px`,
                                '--y': '-10px',
                                '--z': '71px',
                                '--t': delay,
                                '--w': `${cageSize}px`,
                                '--d': `${cageSize}px`,
                                '--h': '190px',
                            }}
                        />
                        <div
                            className="it wasm-connector-label"
                            style={{ '--x': `${x}px`, '--y': '170px', '--z': '73px', '--t': delay } as CssVars}
                        >
                            {connector.label}
                        </div>
                    </Fragment>
                );
            })}
        </div>
    );
}
