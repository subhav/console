/**
 * The page a phone has, once it's paired: the host's sessions, and one of them
 * at a time, by the page's address (#session=ID, or #new), so that the phone's
 * own Back goes back to the list. The console in it is the same as anywhere.
 *
 * @license GPL-3.0
 */
import {ToastElement} from "../ui/toast.js";
import {ConversationElement} from "./conversation.js";
import {IOS} from "./look.js";
import {PairElement, paired} from "./pair.js";
import {SessionElement} from "./session.js";
import {SessionsElement} from "./sessions.js";

document.documentElement.classList.add(IOS ? "ios" : "android");
if (IOS) {
    // It zooms in on small text as it's typed in, unless told this; which it
    // doesn't heed when the user zooms, as others would.
    document.querySelector("meta[name=viewport]")?.setAttribute("content", "width=device-width, initial-scale=1, maximum-scale=1, viewport-fit=cover");
}

const main = document.createElement("main");
const toast = new ToastElement();
const sessions = new SessionsElement(() => check());
document.body.append(main, toast);

/** Whether it's one session, of a shell or an agent. @param {Element | null} el @returns {el is SessionElement | ConversationElement} */
const isOne = (el) => el instanceof SessionElement || el instanceof ConversationElement;

/** Whether the list is what the page's address before this one shows, to go back to. */
let listed = false;

/** Shows what the page's address says. */
function show() {
    const at = new URLSearchParams(location.hash.slice(1));
    const session = at.get("session") ?? undefined, agent = at.get("agent");
    const now = main.firstElementChild;
    if (isOne(now)) {
        if (now.isConnected && session && now.id === `session-${session}`) return;
        now.leave();
    }
    if (!session && !at.has("new")) {
        document.title = "Console";
        listed = true;
        main.replaceChildren(sessions);
        return;
    }
    const on = {
        shown: (/** @type {string} */ id) => history.replaceState(null, "", `#session=${id}`),
        back,
        lost: check,
        note: (/** @type {string} */ text) => toast.show(text),
    };
    main.replaceChildren(session && agent ? new ConversationElement(session, agent, on) : new SessionElement(session, on));
}

/** Back to the list, as the phone's own Back goes. */
function back() {
    if (listed) history.back();
    else location.replace("#");
}

/** Shows how to pair the phone, if it no longer is, or never was. */
async function check() {
    if (await paired()) return true;
    const now = main.firstElementChild;
    if (isOne(now)) now.leave();
    if (!(now instanceof PairElement)) main.replaceChildren(new PairElement(show));
    return false;
}

/** The room there is: an iPhone's keyboard goes over the page, and doesn't change its size. */
function fit() {
    const view = visualViewport;
    if (!view || view.scale > 1) return;
    const {style, classList} = document.documentElement;
    style.setProperty("--top", `${view.offsetTop}px`);
    style.setProperty("--height", `${view.height}px`);
    classList.toggle("typing", view.height < screen.height * 0.7);
}
visualViewport?.addEventListener("resize", fit);
visualViewport?.addEventListener("scroll", fit);
fit();

// A link to pair with has its code after the #, which no server is sent; and it's
// no use again.
const code = new URLSearchParams(location.hash.slice(1)).get("pair");
if (code) history.replaceState(null, "", location.pathname);
addEventListener("hashchange", () => !(main.firstElementChild instanceof PairElement) && show());
if (await paired()) show();
else main.replaceChildren(new PairElement(show, code ?? ""));
