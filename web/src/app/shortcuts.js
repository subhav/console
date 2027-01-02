/**
 * Shortcuts: addresses saved with a name, in the settings. Here is what's done to
 * those there are; what choosing one does is in places.js.
 *
 * @typedef {import("./settings.js").Shortcut} Shortcut
 */
import {baseName} from "../console/session.js";
import {changeSettings, settings, wrong} from "./settings-file.js";

/**
 * The one to a folder, if it's saved: that runs a command, or if none is
 * given, the one that only goes there, or else any.
 * @param {string} host what the app calls it
 * @param {string} folder with home as ~
 * @param {string} [run]
 */
export function shortcutTo(host, folder, run) {
    const there = settings.shortcuts.filter((s) => (s.host ?? "") === host && s.folder === folder);
    return run ? there.find((s) => s.run === run) : there.find(onlyGoes) ?? there[0];
}

/** Whether it's only a folder: a shell there is can go to it. @param {Shortcut} s */
export const onlyGoes = (s) => !s.shell && !s.run;

/**
 * Saves one, named for its folder or its command.
 * @param {string} host
 * @param {string} folder
 * @param {string} [run]
 * @returns {Promise<Shortcut>}
 */
export async function addShortcut(host, folder, run) {
    const s = tidy({name: nameFor(folder, run), host, folder, run});
    await change((all) => [...all, s]);
    return s;
}

/** Saves one as it's been changed; or with nothing, no longer. @param {Shortcut} was @param {Shortcut} [now] */
export async function changeShortcut(was, now) {
    await change((all) => all.flatMap((s) => same(s, was) ? now ? tidy(now) : [] : s));
}

/** @param {(all: Shortcut[]) => Shortcut[]} to */
async function change(to) {
    // Those in the file can't be read, so they'd be lost.
    if (wrong.includes("shortcuts")) throw new Error("Couldn't save the shortcut: those in settings.json aren't valid");
    await changeSettings({shortcuts: to(settings.shortcuts)});
}

/** Without what's empty. @param {Shortcut} s @returns {Shortcut} */
const tidy = ({name, host, folder, shell, run}) => ({name, ...host && {host}, folder, ...shell && {shell}, ...run && {run}});

/** @param {Shortcut} a @param {Shortcut} b */
const same = (a, b) => JSON.stringify(tidy(a)) === JSON.stringify(tidy(b));

/**
 * What to call one: its folder's name, with more of its path if another has
 * that already; or its command, without its options.
 * @param {string} folder
 * @param {string} [run]
 */
function nameFor(folder, run) {
    if (run) return run.trim().split(/\s+/).filter((word) => !word.startsWith("-")).slice(0, 2).join(" ") || run;
    const parts = folder.split("/");
    const names = parts.map((_, i) => parts.slice(-1 - i).join("/"));
    return names.find((name) => name && !settings.shortcuts.some((s) => s.name === name)) ?? baseName(folder);
}
