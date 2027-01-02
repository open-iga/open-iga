import { describe, expect, it } from 'vitest';
import {
    JOURNEY_STEP,
    computeCamera,
    computeCopyOpacity,
    computeScaleFactor,
    computeTargetPosition,
    formatLayerTransform,
    stepPosition,
} from './camera.ts';

describe('camera', () => {
    it('computes wide desktop camera with fixed tilt, turn, and right offset', () => {
        const camera = computeCamera(2, 1440, 900, true, 1440);

        expect(camera.tilt).toBe(52);
        expect(camera.turn).toBe(-25);
        expect(camera.x).toBe(288);
        expect(camera.y).toBe(2 * JOURNEY_STEP);
        expect(camera.scale).toBeCloseTo((1440 * 0.58) / 1130, 5);
    });

    it('interpolates phone camera width between stops', () => {
        const atDrift = computeCamera(1, 390, 354, false, 1440);
        const atHalf = computeCamera(1.5, 390, 354, false, 1440);
        const atCore = computeCamera(2, 390, 354, false, 1440);

        expect(atDrift.x).toBe(0);
        expect(atDrift.scale).toBeGreaterThan(atHalf.scale);
        expect(atHalf.scale).toBeGreaterThan(atCore.scale);
    });

    it('computes target position across sticky stops with smoothstep transitions', () => {
        const stops = [
            { top: 0, height: 1620 },
            { top: 1620, height: 1620 },
            { top: 3240, height: 900 },
        ];

        expect(computeTargetPosition(0, 0, 900, stops)).toBe(0);
        expect(computeTargetPosition(720, 0, 900, stops)).toBe(0);
        expect(computeTargetPosition(1170, 0, 900, stops)).toBeCloseTo(0.5, 5);
        expect(computeTargetPosition(1620, 0, 900, stops)).toBe(1);
        expect(computeTargetPosition(3240, 0, 900, stops)).toBe(2);
    });

    it('scales --k only on wide screens larger than 1440x900 up to 3x', () => {
        expect(computeScaleFactor(1440, 900, true)).toBe(1);
        expect(computeScaleFactor(1920, 1080, true)).toBeCloseTo(1080 / 900, 5);
        expect(computeScaleFactor(3840, 2160, true)).toBeCloseTo(2160 / 900, 5);
        expect(computeScaleFactor(8000, 6000, true)).toBe(3);
        expect(computeScaleFactor(390, 844, false)).toBe(1);
    });

    it('computes copy opacity and reduced-motion position stepping', () => {
        expect(computeCopyOpacity(1, 1, true)).toBe(1);
        expect(computeCopyOpacity(1.5, 1, true)).toBe(0);
        expect(computeCopyOpacity(1, 1, false)).toBe(1);
        expect(computeCopyOpacity(2, 1, false)).toBe(0.25);

        expect(stepPosition(0.2, 1.4, 0.016, true)).toBe(1);
        expect(stepPosition(-1, 2.3, 0.016, false)).toBe(2.3);
        expect(stepPosition(0, 1, 0.016, false)).toBeGreaterThan(0);
        expect(stepPosition(0, 1, 0.016, false)).toBeLessThan(1);
    });

    it('ties perspective to camera scale in transform string', () => {
        const camera = computeCamera(0, 1440, 900, true, 1440);
        const transform = formatLayerTransform(camera, 0);

        expect(transform).toContain(`perspective(${3140 * camera.scale}px)`);
        expect(transform).toContain(`scale3d(${camera.scale},${camera.scale},${camera.scale})`);
    });
});
