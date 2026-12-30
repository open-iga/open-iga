import type { WorkflowContent, WorkflowStep } from '../content/types.ts';
import type { CssVars } from './box.tsx';
import { Slab } from './slab.tsx';

type WorkflowSceneProps = {
    scene: WorkflowContent['scene'];
};

type StepPlacement = {
    x: number;
    y: number;
    width: number;
    height: number;
    delay: string;
    isWide: boolean;
};

function computeStepPlacement(
    step: WorkflowStep,
    index: number,
    count: number,
    hasParallelStart: boolean,
): StepPlacement {
    const delay = `${Number((index * 0.08).toFixed(2))}s`;

    if (hasParallelStart && index < 2) {
        return {
            x: index === 0 ? -210 : 210,
            y: -300,
            width: 350,
            height: 140,
            delay,
            isWide: false,
        };
    }

    const height = step.status === 'active' ? 150 : 140;

    if (hasParallelStart) {
        const tailIndex = index - 2;
        const tailCount = count - 2;
        const pitch = tailCount <= 2 ? 280 : Math.min(280, Math.round(560 / tailCount));
        const startY = tailCount <= 2 ? 20 : 20 - (tailCount - 2) * 30;

        return {
            x: 0,
            y: startY + tailIndex * pitch,
            width: 400,
            height,
            delay,
            isWide: true,
        };
    }

    return {
        x: 0,
        y: Math.round((index - (count - 1) / 2) * 260),
        width: 400,
        height,
        delay,
        isWide: true,
    };
}

export function WorkflowScene({ scene }: WorkflowSceneProps) {
    const count = scene.steps.length;
    const hasParallelStart = count >= 3 && scene.steps[0]?.status === 'done' && scene.steps[1]?.status === 'done';

    return (
        <div className="g stopg">
            {hasParallelStart ? (
                <div className="it workflow-bracket" style={{ '--y': '-190px', '--z': '3px' } as CssVars} />
            ) : null}

            {scene.steps.map((step, index) => {
                const placement = computeStepPlacement(step, index, count, hasParallelStart);
                const isActive = step.status === 'active';
                const slabClass = [
                    'workflow-step',
                    placement.isWide ? 'workflow-step--wide' : '',
                    isActive ? 'slab--primary workflow-step--active' : '',
                ]
                    .filter(Boolean)
                    .join(' ');
                const detailClass = `sub workflow-step-detail workflow-step-detail--${step.status}`;

                return (
                    <Slab
                        key={step.name}
                        className={slabClass}
                        style={{
                            '--x': `${placement.x}px`,
                            '--y': `${placement.y}px`,
                            '--z': '40px',
                            '--t': placement.delay,
                            width: `${placement.width}px`,
                            height: `${placement.height}px`,
                        }}
                    >
                        <div className="mid workflow-step-name">{step.name}</div>
                        <div className={detailClass}>
                            {step.status === 'done' ? `✓ ${step.detail}` : null}
                            {step.status === 'active' ? (
                                <>
                                    <span className="pulse">●</span> {step.detail}
                                </>
                            ) : null}
                            {step.status === 'pending' ? step.detail : null}
                        </div>
                    </Slab>
                );
            })}
        </div>
    );
}
