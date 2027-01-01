export type CameraState = {
    tilt: number;
    turn: number;
    x: number;
    y: number;
    scale: number;
};

export type StopMeasure = {
    top: number;
    height: number;
};

export const JOURNEY_STEP = 1700;
export const NARROW_LAYOUT_QUERY = '(max-width:639px),(max-width:1023px) and (max-aspect-ratio:13/10)';
export const GLIDE_QUERY = '(max-width:1023px),(pointer:coarse)';
export const REDUCED_MOTION_QUERY = '(prefers-reduced-motion: reduce)';

const TILT = 52;
const TURN = -25;
const SCENE_WIDTH = 1130;
const SCENE_HEIGHT = 940;
const PHONE_WIDTHS = [860, 1170, 1170, 1160, 1060, 1000, 900] as const;

export function clamp(value: number, min = 0, max = 1): number {
    return Math.max(min, Math.min(max, value));
}

export function computeScaleFactor(viewportWidth: number, viewportHeight: number, isWide: boolean): number {
    if (!isWide) {
        return 1;
    }

    return Math.max(1, Math.min(viewportWidth / 1440, viewportHeight / 900, 3));
}

export function computeCamera(
    position: number,
    stageWidth: number,
    stageHeight: number,
    isWide: boolean,
    maxWideWidth: number,
): CameraState {
    const clampedPos = Math.max(0, position);
    const index = Math.min(Math.floor(clampedPos), PHONE_WIDTHS.length - 1);
    const nextIndex = Math.min(index + 1, PHONE_WIDTHS.length - 1);
    const startWidth = PHONE_WIDTHS[index] ?? SCENE_WIDTH;
    const endWidth = PHONE_WIDTHS[nextIndex] ?? SCENE_WIDTH;
    const phoneWidth = startWidth + (endWidth - startWidth) * (clampedPos - index);

    const scale = isWide
        ? Math.min((Math.min(stageWidth, maxWideWidth) * 0.58) / SCENE_WIDTH, (stageHeight * 0.86) / SCENE_HEIGHT)
        : Math.min((stageWidth * 0.98) / phoneWidth, stageHeight / SCENE_HEIGHT);

    return {
        tilt: TILT,
        turn: TURN,
        x: isWide ? Math.min(stageWidth, maxWideWidth) * 0.2 : 0,
        y: position * JOURNEY_STEP,
        scale,
    };
}

export function computeTargetPosition(
    scrollY: number,
    offset: number,
    viewHeight: number,
    stops: readonly StopMeasure[],
): number {
    const y = scrollY + offset;

    for (let index = stops.length - 1; index > 0; index--) {
        const current = stops[index];
        const previous = stops[index - 1];

        if (!current || !previous) {
            continue;
        }

        if (y >= current.top) {
            return index;
        }

        const from = previous.top + Math.max(0, previous.height - viewHeight);

        if (y >= from) {
            const span = current.top - from;
            const fraction = span > 0 ? clamp((y - from) / span) : 1;

            return index - 1 + fraction * fraction * (3 - 2 * fraction);
        }
    }

    return 0;
}

export function computeCopyOpacity(position: number, index: number, isWide: boolean): number {
    if (!isWide) {
        return Math.round(position) === index ? 1 : 0.25;
    }

    return clamp(1.3 - 4.6 * Math.abs(position - index));
}

export function stepPosition(current: number, target: number, dt: number, reducedMotion: boolean): number {
    if (reducedMotion) {
        return Math.round(target);
    }

    if (current < 0) {
        return target;
    }

    const next = current + (target - current) * (1 - Math.exp(-dt * 7));

    return Math.abs(target - next) < 0.0006 ? target : next;
}

export function formatLayerTransform(camera: CameraState, offsetY: number): string {
    return `translate(${camera.x}px,20px) perspective(${3140 * camera.scale}px) scale3d(${camera.scale},${camera.scale},${camera.scale}) rotateX(${camera.tilt}deg) rotateZ(${camera.turn}deg) translate3d(0,${offsetY}px,0)`;
}

// The same view without perspective. All parts of a scene are then in one flat drawing.
export function formatFlatTransform(camera: CameraState): string {
    return `translate(${camera.x}px,20px) scale(${camera.scale}) scaleY(${Math.cos((camera.tilt * Math.PI) / 180)}) rotate(${camera.turn}deg)`;
}

// Scenes move along the line. One step moves a scene fully out of the stage.
export function computeGlideOffset(steps: number, stageHeight: number): string {
    const y = steps * stageHeight * 1.05;
    const slope = Math.tan((-TURN * Math.PI) / 180) / Math.cos((TILT * Math.PI) / 180);

    return `${y * slope}px ${y}px`;
}
