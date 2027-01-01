import { describe, expect, it } from 'vitest';
import { findSwipeTarget, type SwipeStop } from './swipe.ts';

const element = {} as HTMLElement;
const stops: SwipeStop[] = [
    { element, scrollY: 0, endScrollY: 0 },
    { element, scrollY: 344, endScrollY: 344 },
    { element, scrollY: 688, endScrollY: 788 },
    { element, scrollY: 1132, endScrollY: 1132 },
];

describe('swipe', () => {
    it('moves exactly one stop, also when the finger moves past more stops', () => {
        expect(findSwipeTarget(0, 30, stops)).toBe(1);
        expect(findSwipeTarget(0, 800, stops)).toBe(1);
        expect(findSwipeTarget(1132, 100, stops)).toBe(2);
    });

    it('stays on the stop after a very small movement and at both ends of the page', () => {
        expect(findSwipeTarget(344, 354, stops)).toBe(1);
        expect(findSwipeTarget(0, -60, stops)).toBe(0);
        expect(findSwipeTarget(1132, 1200, stops)).toBe(3);
    });

    it('lets the reader scroll through a text that is taller than the screen', () => {
        expect(findSwipeTarget(688, 740, stops)).toBeNull();
        expect(findSwipeTarget(788, 830, stops)).toBe(3);
        expect(findSwipeTarget(788, 740, stops)).toBeNull();
        expect(findSwipeTarget(688, 640, stops)).toBe(1);
    });
});
