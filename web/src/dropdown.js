/**
 * Has a <select>'s list be as the platform's drop-downs are. What the browser
 * has for it isn't, but on a Mac, where it's a menu of the system's already. The rest of the
 * select is as it was: its value, its form and its events.
 */
import {MenuElement} from "./menu.js";
import {platform} from "./platform.js";

/** The keys that open one. */
const OPENS = [" ", "Enter", "ArrowDown", "ArrowUp"];

/** @param {HTMLSelectElement} select in a .select, where its list goes */
export function dropDown(select) {
    if (platform === "mac") return;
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
        list.showPopover();
        await list.updateComplete;
        /** @type {HTMLElement | null} */ (list.querySelector("[aria-checked=true]"))?.focus();
    };
    // A press closes the list, as one anywhere does; and then the click isn't to open it again.
    let closes = false;
    select.addEventListener("mousedown", (e) => {
        e.preventDefault(); // which would open the browser's
        closes = list.matches(":popover-open");
    });
    select.addEventListener("click", () => {
        if (!closes) void open();
        closes = false;
    });
    select.addEventListener("keydown", (e) => {
        if (!OPENS.includes(e.key)) return;
        e.preventDefault();
        void open();
    });
    list.addEventListener("click", (e) => e.preventDefault()); // not one on the label they're both in, which clicks the select
}
