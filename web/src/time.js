/**
 * Times, in words.
 */

/** How long something took. @param {number} ms */
export function formatDuration(ms) {
    if (ms < 10_000) return `${(ms / 1000).toFixed(1)}s`;
    const s = Math.round(ms / 1000);
    if (s < 60) return `${s}s`;
    const m = Math.floor(s / 60);
    if (m < 60) return `${m}m ${s % 60}s`;
    return `${Math.floor(m / 60)}h ${m % 60}m`;
}

/** How long ago, roughly: "2 hours ago". @param {number} [then] @param {Intl.RelativeTimeFormatStyle} [style] */
export function ago(then = Date.now(), style = "long") {
    const minutes = (Date.now() - then) / 60_000;
    const [n, unit] = minutes < 1 ? [0, ""] : minutes < 60 ? [minutes, "minute"] : minutes < 48 * 60 ? [minutes / 60, "hour"] : [minutes / 60 / 24, "day"];
    return unit ? new Intl.RelativeTimeFormat("en", {style}).format(-Math.floor(n), /** @type {Intl.RelativeTimeFormatUnit} */ (unit)) : "just now";
}
