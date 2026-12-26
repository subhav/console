/**
 * What clicking the balloon in About does, which nothing says: it comes
 * loose, and waits in the console, faint, until the next command, when it
 * lifts off.
 * @param {import("./console-tab.js").ConsoleTab} tab
 */
export function letLoose({el, session}) {
    if (el.querySelector(".balloon")) return;
    const balloon = document.createElement("div");
    balloon.className = "balloon";
    balloon.setAttribute("aria-hidden", "true");
    const next = session.nextId;
    const ran = () => {
        if (session.nextId === next) return;
        session.removeEventListener("change", ran);
        balloon.classList.add("off");
    };
    session.addEventListener("change", ran);
    balloon.addEventListener("animationend", () => balloon.classList.contains("off") && balloon.remove());
    el.append(balloon);
}
