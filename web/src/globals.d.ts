import type {ConsoleElement} from "./console.js";

declare global {
  interface HTMLElementTagNameMap {
    "rag-console": ConsoleElement;
  }
}
