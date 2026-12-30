import { useEffect, type RefObject } from 'react';
import {
    JOURNEY_STEP,
    REDUCED_MOTION_QUERY,
    NARROW_LAYOUT_QUERY,
    clamp,
    computeCamera,
    computeCopyOpacity,
    computeScaleFactor,
    computeTargetPosition,
    formatLayerTransform,
    stepPosition,
    type CameraState,
    type StopMeasure,
} from './camera.ts';

type WireElements = {
    group: HTMLElement;
    leg: HTMLElement;
    spark: HTMLElement;
};

function placeLayer(element: HTMLElement, camera: CameraState, offsetY: number): void {
    element.style.transform = formatLayerTransform(camera, offsetY);
}

function markCurrentLink(links: HTMLAnchorElement[], stopIndex: number): void {
    links.forEach((link, index) => {
        if (index + 1 === stopIndex) {
            link.setAttribute('aria-current', 'true');
        } else {
            link.removeAttribute('aria-current');
        }
    });
}

export function useJourney(rootRef: RefObject<HTMLDivElement | null>): void {
    useEffect(() => {
        const root = rootRef.current;

        if (!root) {
            return;
        }

        const stage = root.querySelector<HTMLElement>('.stage');

        if (!stage) {
            return;
        }

        const groups = Array.from(stage.querySelectorAll<HTMLElement>('.stopg'));
        const stops = Array.from(root.querySelectorAll<HTMLElement>('.stop'));
        const linkGroups = Array.from(stage.querySelectorAll<HTMLElement>('.link'));
        const base = linkGroups[0];
        const grid = base?.querySelector<HTMLElement>('.ground i');

        if (!base || !grid) {
            return;
        }

        const wires: WireElements[] = [];

        for (const group of linkGroups.slice(1)) {
            const leg = group.querySelector<HTMLElement>('b');
            const spark = group.querySelector<HTMLElement>('.spark');

            if (leg && spark) {
                wires.push({ group, leg, spark });
            }
        }

        const copies = stops
            .map((stop) => stop.querySelector<HTMLElement>('.copy'))
            .filter((copy): copy is HTMLElement => copy !== null);
        const navLinks = Array.from(root.querySelectorAll<HTMLAnchorElement>('.head .nav a'));
        const { tilt, turn } = computeCamera(0, 0, 0, true, 0);
        stage.style.setProperty('--rx', `${tilt}deg`);
        stage.style.setProperty('--rz', `${turn}deg`);
        const calmQuery = window.matchMedia(REDUCED_MOTION_QUERY);
        const narrowQuery = window.matchMedia(NARROW_LAYOUT_QUERY);

        let measures: StopMeasure[] = [];
        let position = -1;
        let markedStop = -1;
        let rafId = 0;
        let lastTime = 0;
        let isWide = true;
        let viewHeight = 900;
        let stageWidth = 0;
        let stageHeight = 0;
        let scrollOffset = 0;
        let maxWideWidth = 1440;

        const draw = (now: number): void => {
            rafId = 0;
            const target = computeTargetPosition(window.scrollY, scrollOffset, viewHeight, measures);
            const dt = lastTime ? Math.min(0.05, (now - lastTime) / 1000) : 0.016;
            lastTime = now;
            position = stepPosition(position, target, dt, calmQuery.matches);

            const camera = computeCamera(position, stageWidth, stageHeight, isWide, maxWideWidth);
            const nearest = Math.round(position);

            base.style.visibility = 'visible';
            placeLayer(base, camera, 0);
            grid.style.translate = `0 ${-(camera.y % 60)}px`;

            wires.forEach(({ group, leg, spark }, index) => {
                const progress = clamp(position - index);
                group.style.visibility = position > index - 0.95 && position < index + 1.95 ? 'visible' : 'hidden';
                placeLayer(group, camera, index * JOURNEY_STEP - camera.y);
                leg.style.transform = `scaleY(${progress})`;
                spark.style.opacity = progress > 0 && progress < 1 ? '1' : '0';
                spark.style.transform = `translateY(${progress * JOURNEY_STEP}px)`;
            });

            groups.forEach((group, index) => {
                const isOn = String(position > index - 0.3);
                group.style.visibility = Math.abs(position - index) < 0.97 ? 'visible' : 'hidden';

                if (group.dataset.on !== isOn) {
                    group.dataset.on = isOn;
                }

                placeLayer(group, camera, index * JOURNEY_STEP - camera.y);
            });

            copies.forEach((copy, index) => {
                copy.style.opacity = String(computeCopyOpacity(position, index, isWide));
            });

            if (nearest !== markedStop) {
                markedStop = nearest;
                markCurrentLink(navLinks, nearest);
            }

            if (position !== target && !calmQuery.matches) {
                rafId = window.requestAnimationFrame(draw);
            } else {
                lastTime = 0;
            }
        };

        const kick = (): void => {
            if (!rafId) {
                rafId = window.requestAnimationFrame(draw);
            }
        };

        const measureLayout = (immediate = false): void => {
            isWide = !narrowQuery.matches;

            const scaleFactor = computeScaleFactor(window.innerWidth, window.innerHeight, isWide);
            root.style.setProperty('--k', String(scaleFactor));
            root.style.setProperty('--cw', `${Math.min(window.innerWidth, 1440 * scaleFactor)}px`);
            maxWideWidth = 1440 * scaleFactor;

            stageWidth = stage.offsetWidth;
            stageHeight = stage.offsetHeight;
            scrollOffset = isWide ? 0 : 76 + stageHeight;
            viewHeight = document.documentElement.clientHeight - scrollOffset;
            measures = stops.map((stop) => ({
                top: stop.getBoundingClientRect().top + window.scrollY,
                height: stop.offsetHeight,
            }));

            if (immediate) {
                draw(performance.now());
            } else {
                kick();
            }
        };

        const handleResize = (): void => {
            measureLayout(false);
        };

        measureLayout(true);

        const observer = new ResizeObserver(handleResize);
        observer.observe(root);
        window.addEventListener('resize', handleResize);
        window.addEventListener('scroll', kick, { passive: true });
        calmQuery.addEventListener('change', kick);

        return () => {
            window.cancelAnimationFrame(rafId);
            observer.disconnect();
            window.removeEventListener('resize', handleResize);
            window.removeEventListener('scroll', kick);
            calmQuery.removeEventListener('change', kick);
        };
    }, [rootRef]);
}
