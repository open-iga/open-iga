import type { DriftContent } from '../content/types.ts';
import { Box, type CssVars } from './box.tsx';

type DriftSceneProps = {
    scene: DriftContent['scene'];
};

type AccountCell = {
    key: string;
    x: number;
    y: number;
    delay: string;
    isDrift: boolean;
};

const GRID_SIZE = 5;
const LOCK_CLOSED = 'M6 11V7a5 5 0 0 1 10 0v4';
const LOCK_OPEN = 'M6 11V6a5 5 0 0 1 9.6-2';

function buildAccountCells(): AccountCell[] {
    const cells: AccountCell[] = [];

    for (let row = 0; row < GRID_SIZE; row++) {
        // Right to left, so a closer box is drawn over the box behind it.
        for (let col = GRID_SIZE - 1; col >= 0; col--) {
            cells.push({
                key: `${row}-${col}`,
                x: (col - 2) * 150,
                y: (row - 2) * 150,
                delay: `${Number(((row + col) * 0.04).toFixed(2))}s`,
                isDrift: row === 2 && col === 2,
            });
        }
    }

    return cells;
}

const ACCOUNT_CELLS = buildAccountCells();

export function DriftScene({ scene }: DriftSceneProps) {
    return (
        <div className="g stopg">
            {ACCOUNT_CELLS.map((cell) => (
                <Box
                    key={cell.key}
                    className={cell.isDrift ? 'box--account-drift' : 'box--account'}
                    style={{
                        '--x': `${cell.x}px`,
                        '--y': `${cell.y}px`,
                        '--t': cell.delay,
                        '--w': '112px',
                        '--d': '112px',
                        '--h': cell.isDrift ? '190px' : '56px',
                    }}
                    top={
                        <svg
                            width="44"
                            height="48"
                            viewBox="0 0 22 24"
                            fill="none"
                            stroke={cell.isDrift ? '#ffffff' : '#0d9488'}
                            strokeWidth="2.2"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                        >
                            <rect x="3" y="11" width="16" height="11" rx="2" />
                            <path d={cell.isDrift ? LOCK_OPEN : LOCK_CLOSED} />
                        </svg>
                    }
                />
            ))}

            <div className="it face drift-callout" style={{ '--z': '236px', '--t': '0.5s' } as CssVars}>
                <div>{scene.callout}</div>
                <div className="sub drift-callout-detail">{scene.detail}</div>
            </div>
        </div>
    );
}
