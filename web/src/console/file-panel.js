/**
 * <rag-file>: a file a link in output names, to read beside the console: its
 * lines, numbered and colored, with the one the link is at in view; or a picture.
 */
import {EditorState, EditorView, StreamLanguage, classHighlighter, defaultKeymap, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers, syntaxHighlighting} from "@vendor/codemirror";
import {dark} from "./appearance.js";
import {fileAt} from "./opening.js";

export class FileElement extends HTMLElement {
    /**
     * @param {string} uri a file:// link
     * @param {Promise<import("./file-tab.js").File>} file
     */
    constructor(uri, file) {
        super();
        const {path, line = 1, col = 1} = fileAt(uri);
        this.tabIndex = -1; // to scroll a picture by, or read a message
        this.heading = path.split("/").at(-1) || path;
        this.description = path;
        /** @type {EditorView | null} */
        this.view = null;
        /** A picture's address, till it's closed. */
        this.picture = "";
        this.show(file, line, col);
    }

    /**
     * @param {Promise<import("./file-tab.js").File>} file
     * @param {number} line
     * @param {number} col
     */
    async show(file, line, col) {
        const f = await file;
        if ("error" in f) {
            this.textContent = f.error;
            this.classList.add("message");
            return;
        }
        if ("picture" in f) {
            if (!this.isConnected) return URL.revokeObjectURL(f.picture); // closed meanwhile
            this.picture = f.picture;
            this.append(Object.assign(new Image(), {src: f.picture, alt: this.heading}));
            this.classList.add("picture");
            return;
        }
        const mode = await language(this.heading, f.text).catch(() => null); // plain, without
        const state = EditorState.create({
            doc: f.text,
            extensions: [
                EditorState.readOnly.of(true),
                EditorView.darkTheme.of(dark()),
                EditorView.contentAttributes.of({"aria-label": this.description, "aria-readonly": "true"}),
                lineNumbers(), highlightActiveLine(), highlightActiveLineGutter(),
                keymap.of(defaultKeymap),
                syntaxHighlighting(classHighlighter),
                ...(mode ? [StreamLanguage.define(mode)] : []),
            ],
        });
        const at = state.doc.line(Math.min(line, state.doc.lines));
        const anchor = Math.min(at.from + col - 1, at.to);
        this.view = new EditorView({state, parent: this, scrollTo: EditorView.scrollIntoView(anchor, {y: "center"})});
        this.view.dispatch({selection: {anchor}});
    }

    focus() {
        if (this.view) this.view.focus();
        else super.focus();
    }

    disconnectedCallback() {
        this.view?.destroy();
        this.view = null;
        URL.revokeObjectURL(this.picture);
    }
}

/**
 * The language of a file, by its name, or its first line (#!), if there's one
 * to color it with.
 * @param {string} name
 * @param {string} text
 * @returns {Promise<any>}
 */
async function language(name, text) {
    const modes = /** @type {Record<string, any>} */ ((await import("@vendor/modes")).modes);
    const program = /^#!.*?\/(?:env +)?([a-z]+)[\d.]*(?:\s|$)/.exec(text.slice(0, 200))?.[1];
    const by = [name.toLowerCase(), name.toLowerCase().split(".").slice(1).at(-1) ?? "", program ?? ""];
    return by.map((key) => Object.hasOwn(modes, key) ? modes[key] : null).find(Boolean) ?? null;
}

customElements.define("rag-file", FileElement);
