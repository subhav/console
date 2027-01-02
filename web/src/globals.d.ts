import type {ConsoleElement} from "./console/console.js";

declare global {
  interface HTMLElementTagNameMap {
    "rag-console": ConsoleElement;
  }
}
