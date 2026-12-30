import type { CoreContent } from '../content/types.ts';
import { Box } from './box.tsx';
import { Slab } from './slab.tsx';

type CoreSceneProps = {
    scene: CoreContent['scene'];
};

type ModulePlacement = {
    x: number;
    y: number;
    width: number;
    delay: string;
};

const COLUMNS = 3;
const INNER_WIDTH = 818;
const MODULE_GAP = 16;
const ROW_PITCH = 134;

function computeModulePlacement(index: number, count: number): ModulePlacement {
    const row = Math.floor(index / COLUMNS);
    const col = index % COLUMNS;
    const rowCount = Math.min(COLUMNS, count - row * COLUMNS);
    const width = (INNER_WIDTH - MODULE_GAP * (rowCount - 1)) / rowCount;
    const x = (col - (rowCount - 1) / 2) * (width + MODULE_GAP);
    const y = -155 + row * ROW_PITCH;
    const extraDelay = index === count - 1 && rowCount === 1 ? 0.02 : 0;
    const delay = `${Number((0.1 + index * 0.05 + extraDelay).toFixed(2))}s`;

    return { x, y, width, delay };
}

export function CoreScene({ scene }: CoreSceneProps) {
    const count = scene.modules.length;
    const rows = Math.ceil(count / COLUMNS);
    const boxDepth = 152 + rows * ROW_PITCH;
    const boxY = -73 + ((rows - 3) * ROW_PITCH) / 2;
    const dbY = 350 + Math.max(0, rows - 3) * ROW_PITCH;

    return (
        <div className="g stopg">
            <Box
                className="box--core"
                style={{ '--y': `${boxY}px`, '--w': '900px', '--d': `${boxDepth}px`, '--h': '50px' }}
                topClassName="core-base-top"
                top={
                    <>
                        <span className="core-base-title">{scene.title}</span>
                        <span className="sub core-base-subtitle">{scene.subtitle}</span>
                    </>
                }
            />

            {scene.modules.map((mod, index) => {
                const placement = computeModulePlacement(index, count);

                return (
                    <Slab
                        key={mod.name}
                        className="core-module"
                        style={{
                            '--x': `${placement.x}px`,
                            '--y': `${placement.y}px`,
                            '--z': '70px',
                            '--t': placement.delay,
                            width: `${placement.width}px`,
                        }}
                    >
                        <div className="mod core-module-name">{mod.name}</div>
                        <div className="sub core-module-detail">{mod.detail}</div>
                    </Slab>
                );
            })}

            <Slab className="core-db" style={{ '--y': `${dbY}px`, '--z': '30px', '--t': '0.5s' }}>
                <div className="mid core-db-name">{scene.database.name}</div>
                <div className="sub core-db-detail">{scene.database.detail}</div>
            </Slab>
        </div>
    );
}
