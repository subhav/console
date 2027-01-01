/**
 * The controls of a form that the window has to draw: a drop-down and a switch.
 * They're plain HTML, a <select> and a checkbox, and where the browser has the
 * system's own for one, as on a Mac, it stays as it is. Else it gets a class
 * here, by which the style sheets draw it; nothing of theirs is on one that's
 * the system's, which a browser stops drawing as such once it's painted.
 */
import {render} from "lit";
import {symbol} from "./icons.js";
import {MenuElement} from "./menu.js";
import {conventions} from "./platform.js";

/** The keys that open a drop-down. */
const OPENS = [" ", "Enter", "ArrowDown", "ArrowUp", "F4"];

/** @param {HTMLFormElement} form */
export function drawControls(form) {
    // Safari's, and so the Mac app's, draws the switch attribute.
    if (!("switch" in HTMLInputElement.prototype)) for (const box of form.querySelectorAll("[role=switch]")) box.classList.add("switch");
    if (conventions.drawnDropDowns) for (const select of form.querySelectorAll("select")) dropDown(select);
}

/**
 * Draws a <select> of a form's as the platform's.
 * @param {HTMLSelectElement} select
 */
function dropDown(select) {
    const box = document.createElement("span");
    box.className = "select";
    select.classList.add("field");
    select.replaceWith(box);
    render(symbol("chevron"), box);
    box.prepend(select);
    platformList(select);
}

/**
 * Has one that's flat till it's pressed, as the words of a prompt's are, list
 * its choices as the platform's menus do. It may be Lit's.
 * @param {HTMLSelectElement} select
 */
export function flatDropDown(select) {
    if (!conventions.drawnDropDowns || select.nextElementSibling instanceof MenuElement) return;
    platformList(select).under(select);
}

/**
 * Has a <select>'s list be as the platform's are, beside it in the page. The rest
 * of it is as it was: its value, its form and its events.
 * @param {HTMLSelectElement} select
 */
function platformList(select) {
    const list = new MenuElement(() => [...select.options].map((option) => ({
        text: option.text, checked: option.selected, run() {
            if (option.selected) return;
            select.value = option.value;
            select.dispatchEvent(new Event("change", {bubbles: true}));
        },
    })));
    list.asWritten = true;
    select.after(list);
    const open = async () => {
        select.focus();
        list.style.setProperty("--chosen", String(select.selectedIndex)); // which may be over the select
        list.style.setProperty("--count", String(select.options.length));
        list.showPopover({source: select});
        await list.updateComplete;
        /** @type {HTMLElement | null} */ (list.querySelector("[aria-checked=true]"))?.focus();
    };
    // A press closes the list, as one anywhere does; and then the click isn't to open it again.
    let closes = false;
    select.addEventListener("mousedown", (e) => {
        e.preventDefault(); // which would open the browser's
        closes = list.matches(":popover-open");
    });
    select.addEventListener("click", (e) => {
        e.preventDefault(); // so would one on its label
        if (!closes) void open();
        closes = false;
    });
    select.addEventListener("keydown", (e) => {
        if (!OPENS.includes(e.key)) return;
        e.preventDefault();
        void open();
    });
    list.addEventListener("click", (e) => e.preventDefault()); // not one on the label they're both in, which clicks the select
    return list;
}
