export const GLIDE_DURATION = 800;

export function flashSpark(spark: HTMLElement): void {
    spark.animate([{ opacity: 0 }, { opacity: 1, offset: 0.2 }, { opacity: 1, offset: 0.7 }, { opacity: 0 }], {
        duration: GLIDE_DURATION,
    });
}
