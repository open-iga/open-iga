import { useEffect, type RefObject } from 'react';
import { GLIDE_DURATION, flashSpark } from './glide.ts';
import {
    GLIDE_QUERY,
    JOURNEY_STEP,
    REDUCED_MOTION_QUERY,
    NARROW_LAYOUT_QUERY,
    clamp,
    computeCamera,
    computeCopyOpacity,
    computeGlideOffset,
    computeScaleFactor,
    computeTargetPosition,
    formatFlatTransform,
    formatLayerTransform,
    stepPosition,
    type CameraState,
    type StopMeasure,
} from './camera.ts';
import { watchSwipes, type SwipeStop } from './swipe.ts';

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

        const header = root.querySelector<HTMLElement>('.head');

        if (!stage || !header) {
            return;
        }

        const groups = Array.from(stage.querySelectorAll<HTMLElement>('.stopg'));
        const glides = Array.from(stage.querySelectorAll<HTMLElement>('.glide'));
        const stops = Array.from(root.querySelectorAll<HTMLElement>('.stop'));
        const linkGroups = Array.from(stage.querySelectorAll<HTMLElement>('.link'));
        const base = linkGroups[0];
        const dots = base?.querySelector<HTMLElement>('.ground i');

        if (!base || !dots) {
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
        const progressMarks = Array.from(stage.querySelectorAll<HTMLElement>('.progress > i'));
        const { tilt, turn } = computeCamera(0, 0, 0, true, 0);
        stage.style.setProperty('--rx', `${tilt}deg`);
        stage.style.setProperty('--rz', `${turn}deg`);
        const calmQuery = window.matchMedia(REDUCED_MOTION_QUERY);
        const narrowQuery = window.matchMedia(NARROW_LAYOUT_QUERY);

        const glideQuery = window.matchMedia(GLIDE_QUERY);

        let measures: StopMeasure[] = [];
        let position = -1;
        let markedStop = -1;
        let needsPlacement = true;
        let firstShown = 0;
        let lastShown = 0;
        let settleTimer = 0;
        let rafId = 0;
        let lastTime = 0;
        let isWide = true;
        let viewHeight = 900;
        let stageWidth = 0;
        let stageHeight = 0;
        let scrollOffset = 0;
        let maxWideWidth = 1440;

        const placeCopies = (): void => {
            const nearest = Math.round(position);

            copies.forEach((copy, index) => {
                copy.style.opacity = String(computeCopyOpacity(position, index, isWide));
            });

            if (nearest !== markedStop) {
                markedStop = nearest;
                markCurrentLink(navLinks, nearest);
                progressMarks.forEach((mark, index) => {
                    mark.dataset.current = String(index === nearest);
                });
            }
        };

        const placeScene = (): void => {
            const camera = computeCamera(position, stageWidth, stageHeight, isWide, maxWideWidth);

            base.style.visibility = 'visible';
            placeLayer(base, camera, 0);

            wires.forEach(({ group, leg, spark }, index) => {
                const progress = clamp(position - index);
                group.style.visibility = position > index - 0.95 && position < index + 1.95 ? 'visible' : 'hidden';
                group.style.opacity = '';
                placeLayer(group, camera, index * JOURNEY_STEP - camera.y);
                leg.style.transform = `scaleY(${progress})`;
                spark.style.opacity = progress > 0 && progress < 1 ? '1' : '0';
                spark.style.transform = `translateY(${progress * JOURNEY_STEP}px)`;
            });

            groups.forEach((group, index) => {
                const isOn = String(position > index - 0.3);
                const isShown = String(Math.abs(position - index) < 0.97);

                if (group.dataset.shown !== isShown) {
                    group.dataset.shown = isShown;
                }

                group.style.visibility = isShown === 'true' ? 'visible' : 'hidden';

                if (group.dataset.on !== isOn) {
                    group.dataset.on = isOn;
                }

                placeLayer(group, camera, index * JOURNEY_STEP - camera.y);
            });

            placeCopies();
        };

        // The neighbors stay visible, so the phone has them ready before a glide starts.
        const showGlideRange = (first: number, last: number): void => {
            firstShown = first;
            lastShown = last;

            groups.forEach((group, index) => {
                group.style.visibility = index >= first - 1 && index <= last + 1 ? 'visible' : 'hidden';
            });
        };

        // The line stays in place on the screen. One wire is the part behind the stop, one is the part ahead.
        const placeGlideWires = (): void => {
            const [behind, ahead] = wires;
            const transform = formatFlatTransform(computeCamera(1, stageWidth, stageHeight, isWide, maxWideWidth));
            base.style.visibility = 'visible';
            base.style.transform = transform;
            dots.style.translate = '';

            wires.forEach((wire) => {
                wire.group.style.visibility = wire === behind || wire === ahead ? 'visible' : 'hidden';
                wire.group.style.transform = transform;
                wire.leg.style.transform = `scaleY(${wire === behind ? 1 : 0})`;
                wire.spark.style.opacity = '0';
                wire.spark.style.transform = '';
            });

            if (behind && ahead) {
                behind.group.style.transform = `${transform} translateY(${-JOURNEY_STEP}px)`;
                behind.group.style.opacity = position > 0 ? '1' : '0';
                ahead.group.style.opacity = position < groups.length - 1 ? '1' : '0';
            }
        };

        const placeGlideScene = (): void => {
            groups.forEach((group, index) => {
                const camera = computeCamera(index, stageWidth, stageHeight, isWide, maxWideWidth);
                group.style.transform = formatFlatTransform(camera);
                group.dataset.shown = String(index === position);
                group.dataset.on = 'true';
            });
            glides.forEach((glide, index) => {
                glide.style.translate = computeGlideOffset(index - position, stageHeight);
            });
            placeGlideWires();
            placeCopies();
        };

        const glideToStop = (stop: number): void => {
            if (stop === position && !needsPlacement) {
                return;
            }

            const previous = position;
            position = stop;
            needsPlacement = false;

            if (previous < 0 || calmQuery.matches) {
                showGlideRange(stop, stop);
            } else if (previous !== stop) {
                showGlideRange(Math.min(firstShown, stop), Math.max(lastShown, stop));
                window.clearTimeout(settleTimer);
                settleTimer = window.setTimeout(() => showGlideRange(stop, stop), GLIDE_DURATION + 100);

                if (wires[1]) {
                    flashSpark(wires[1].spark);
                }
            }

            placeGlideScene();
        };

        const draw = (now: number): void => {
            rafId = 0;
            const target = computeTargetPosition(window.scrollY, scrollOffset, viewHeight, measures);

            if (glideQuery.matches) {
                // A small finger movement at the middle must not send the scene back and forth.
                glideToStop(Math.round(Math.abs(target - position) < 0.6 ? position : target));

                return;
            }

            const dt = lastTime ? Math.min(0.05, (now - lastTime) / 1000) : 0.016;
            lastTime = now;
            position = stepPosition(position, target, dt, calmQuery.matches);
            placeScene();
            dots.style.translate = `0 ${-((position * JOURNEY_STEP) % 60)}px`;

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
            needsPlacement = true;

            const scaleFactor = computeScaleFactor(window.innerWidth, window.innerHeight, isWide);
            root.style.setProperty('--k', String(scaleFactor));
            root.style.setProperty('--cw', `${Math.min(window.innerWidth, 1440 * scaleFactor)}px`);
            maxWideWidth = 1440 * scaleFactor;

            stageWidth = stage.offsetWidth;
            stageHeight = stage.offsetHeight;
            scrollOffset = isWide ? 0 : header.offsetHeight + stageHeight;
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

        const getSwipeStops = (): SwipeStop[] => {
            const pageEnd = document.documentElement.scrollHeight - window.innerHeight;
            const swipeStops = stops.map((element, index) => {
                const scrollY = Math.min((measures[index]?.top ?? 0) - scrollOffset, pageEnd);
                const textHeight = element.querySelector<HTMLElement>('.hold')?.offsetHeight ?? 0;
                const hiddenHeight = textHeight - viewHeight;

                return { element, scrollY, endScrollY: scrollY + (hiddenHeight > 2 ? hiddenHeight : 0) };
            });
            const footer = root.querySelector<HTMLElement>('.foot');

            return footer ? [...swipeStops, { element: footer, scrollY: pageEnd, endScrollY: pageEnd }] : swipeStops;
        };

        measureLayout(true);
        const stopWatchingSwipes = watchSwipes(getSwipeStops);

        const observer = new ResizeObserver(handleResize);
        observer.observe(root);
        window.addEventListener('resize', handleResize);
        window.addEventListener('scroll', kick, { passive: true });
        calmQuery.addEventListener('change', kick);

        return () => {
            window.cancelAnimationFrame(rafId);
            window.clearTimeout(settleTimer);
            observer.disconnect();
            stopWatchingSwipes();
            window.removeEventListener('resize', handleResize);
            window.removeEventListener('scroll', kick);
            calmQuery.removeEventListener('change', kick);
        };
    }, [rootRef]);
}
