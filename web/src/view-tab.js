/**
 * A tab with something of another's, to look at beside it: a file, a
 * command's output, the shell's variables. It's where that is, and goes with
 * it; closed, only it goes. (An experiment: else they're in a panel.)
 */
import {Tab} from "./tab.js";

/** @typedef {import("./panel.js").Content} Content */

export class ViewTab extends Tab {
    /**
     * @param {Content} content
     * @param {Tab} from whose it is
     */
    constructor(content, from) {
        super(from.place, from.owner);
        this.from = from;
        this.content = content;
        this.title = [content.heading, from.host, "Raggedy Console"].filter(Boolean).join(" - ");
        this.el.append(content);
    }

    /** Whether it has the same as another. @param {Content} content @param {Tab} from */
    has(content, from) {
        return from === this.from && content.heading === this.content.heading && content.description === this.content.description;
    }

    /** @param {Content} content in place of the same */
    fill(content) {
        this.content.replaceWith(content);
        this.content = content;
    }

    async focus() {
        await Promise.resolve(); // it draws itself first
        if (this.active) this.content.focus();
    }

    get label() {
        return this.content.heading;
    }

    get description() {
        return this.content.description ?? this.content.heading;
    }

    get icon() {
        return this.content.icon ?? "file";
    }

    // Where it is, is where that is.

    get dir() {
        return this.from.dir;
    }

    get home() {
        return this.from.home;
    }

    get host() {
        return this.from.host;
    }

    get about() {
        return this.from.about;
    }

    get reach() {
        return this.from.reach;
    }

    get why() {
        return this.from.why;
    }

    get program() {
        return this.from.program;
    }

    get ownDirs() {
        return this.from.ownDirs;
    }

    /** @param {string} path */
    hasFolder(path) {
        return this.from.hasFolder(path);
    }

    /** @param {string} typed */
    folders(typed) {
        return this.from.folders(typed);
    }

    /** @param {string} path */
    goTo(path) {
        this.from.goTo(path);
    }

    get goesIn() {
        return this.from.goesIn;
    }
}
