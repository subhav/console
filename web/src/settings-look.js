/**
 * Styles the page as the settings say, by variables and classes on its root, which
 * the style sheets go by.
 */
import {appearanceChanged, dark} from "./appearance.js";
import {useTheme} from "./themes.js";

/** @typedef {import("./settings.js").Settings} Settings */

/** Everything but the theme. @param {Settings} settings */
export function lookLike(settings) {
    const {style, classList} = document.documentElement;
    setAppearance(settings);
    style.setProperty("--user-mono", settings.font && `"${CSS.escape(settings.font)}", monospace`);
    style.setProperty("--user-mono-size", `${settings.fontSize}px`);
    style.setProperty("--user-line-spacing", String(settings.lineSpacing));
    classList.toggle("always-tab-bar", settings.alwaysShowTabBar);
    classList.toggle("accent-title-bar", settings.accentTitleBar);
    classList.toggle("trying-layout", settings.experiments.includes("layout"));
    appearanceChanged();
}

/**
 * Has the page be in the user's theme for the light, or for the dark, as the page is.
 * @param {Settings} settings
 * @returns {Promise<string>} what's wrong with it, or ""
 */
export function useThemeOf(settings) {
    setAppearance(settings);
    return useTheme(dark() ? settings.darkTheme : settings.lightTheme, settings.colors, dark());
}

/** Whether the page is light or dark. app.css has it be as the system is, unless this says. @param {Settings} settings */
function setAppearance({appearance}) {
    document.documentElement.style.colorScheme = appearance === "system" ? "" : appearance;
}
