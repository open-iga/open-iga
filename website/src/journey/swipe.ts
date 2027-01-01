export type SwipeStop = {
    element: HTMLElement;
    scrollY: number;
    // The last scroll position that still shows this stop. It differs from scrollY when the text is taller than the screen.
    endScrollY: number;
};

const SWIPE_THRESHOLD = 24;

export function findNearestStop(scrollY: number, stops: readonly SwipeStop[]): number {
    let nearest = 0;
    let nearestDistance = Infinity;

    stops.forEach((stop, index) => {
        const distance = Math.max(stop.scrollY - scrollY, scrollY - stop.endScrollY, 0);

        if (distance < nearestDistance) {
            nearest = index;
            nearestDistance = distance;
        }
    });

    return nearest;
}

// Returns the only stop where this swipe can end, or null while the reader is inside a tall text.
export function findSwipeTarget(startY: number, scrollY: number, stops: readonly SwipeStop[]): number | null {
    const start = findNearestStop(startY, stops);
    const startStop = stops[start];
    const moved = scrollY - startY;

    if (!startStop) {
        return null;
    }

    if (moved > SWIPE_THRESHOLD) {
        const isAtEnd = startY >= startStop.endScrollY - SWIPE_THRESHOLD;

        return isAtEnd ? Math.min(start + 1, stops.length - 1) : null;
    }

    if (moved < -SWIPE_THRESHOLD) {
        const isAtStart = startY <= startStop.scrollY + SWIPE_THRESHOLD;

        return isAtStart ? Math.max(start - 1, 0) : null;
    }

    return startStop.endScrollY > startStop.scrollY ? null : start;
}

// One swipe moves one stop: the browser can only snap to the next stop in the direction of the finger.
export function watchSwipes(getStops: () => SwipeStop[]): () => void {
    let stops: SwipeStop[] = [];
    let startY = 0;
    let target: number | null = null;

    const setTarget = (next: number | null): void => {
        if (next === target) {
            return;
        }

        target = next;
        stops.forEach(({ element }, index) => {
            element.style.scrollSnapAlign = next === null || next === index ? '' : 'none';
        });
    };

    const handleTouchStart = (event: TouchEvent): void => {
        if (event.touches.length > 1) {
            return;
        }

        setTarget(null);
        stops = getStops();
        startY = window.scrollY;
    };

    const handleTouchMove = (): void => {
        setTarget(findSwipeTarget(startY, window.scrollY, stops));
    };

    const handleScrollEnd = (): void => {
        setTarget(null);
    };

    window.addEventListener('touchstart', handleTouchStart, { passive: true });
    window.addEventListener('touchmove', handleTouchMove, { passive: true });
    window.addEventListener('scrollend', handleScrollEnd);

    return () => {
        setTarget(null);
        window.removeEventListener('touchstart', handleTouchStart);
        window.removeEventListener('touchmove', handleTouchMove);
        window.removeEventListener('scrollend', handleScrollEnd);
    };
}
