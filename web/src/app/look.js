/**
 * Has the page look as a window of the platform's does, and as the user has
 * their desktop. What that is, is the style sheets' to say, by classes of the
 * page's root.
 */
import {appearanceChanged} from "../console/appearance.js";
import {launched} from "./launch.js";
import {platform} from "../ui/platform.js";

/**
 * @param {import("./window.js").Frame} [frame] the window's, if it's the app's own
 * @param {() => void} [changed] what to call once its state has changed
 */
export function takeLook(frame, changed = () => {}) {
    const {classList, style} = document.documentElement;
    const {material, gtk3, contrast} = launched();
    classList.add("app-window", platform);
    if (material) classList.add(material);
    const sheet = document.createElement("link");
    if (platform === "gnome" && gtk3) {
        classList.add("gtk3");
        sheet.rel = "stylesheet";
        sheet.href = "./static/platform/gtk3-theme.css";
        sheet.addEventListener("load", appearanceChanged);
        document.head.append(sheet);
    }
    followScale();
    if (!frame) return void classList.toggle("contrast", contrast);
    classList.add("own");
    let font = "", drawn = 0;
    frame.onState(() => {
        const {maximized, fullscreen, buttons, contrast, theme = 0, mono, steady, energySaver} = frame.state;
        classList.toggle("maximized", Boolean(maximized));
        classList.toggle("fullscreen", Boolean(fullscreen));
        classList.toggle("close-left", Boolean(buttons?.split(":")[0].includes("close")));
        classList.toggle("contrast", Boolean(contrast));
        classList.toggle("steady", Boolean(steady));
        classList.toggle("energy-saver", Boolean(energySaver));
        if (mono && mono !== font) {
            font = mono;
            style.setProperty("--desktop-mono", `"${CSS.escape(mono)}", monospace`);
            appearanceChanged();
        }
        // The first is the one the page has loaded with.
        if (theme && drawn && theme !== drawn) sheet.href = `./static/platform/gtk3-theme.css?${theme}`;
        drawn = theme;
        changed();
    });
}

/**
 * Tells the style sheets of the screen's pixels. A border is a whole number of
 * them, which nothing else in CSS is, or can tell: for what's drawn to meet one.
 * And pictures are for how many there are (gtk3-theme.css), which a media query
 * misses larger text in: WebKitGTK magnifies the page for that.
 */
function followScale() {
    const measure = () => {
        const {classList, style} = document.documentElement;
        style.setProperty("--hairline", `${Math.max(1, Math.floor(devicePixelRatio)) / devicePixelRatio}px`);
        classList.toggle("low-dpi", devicePixelRatio === 1);
    };
    measure();
    addEventListener("resize", measure);
    // On a screen of another scale it's the same size, so there's no such event.
    for (const scale of [1, 1.25, 1.5, 1.75, 2, 2.25, 2.5, 3]) matchMedia(`(resolution: ${scale}dppx)`).addEventListener("change", measure);
}
