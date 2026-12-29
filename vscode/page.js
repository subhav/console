/** The HTML of a console's page, which runs webview/main.js. */
import {randomBytes} from "node:crypto";
import {existsSync} from "node:fs";
import * as vscode from "vscode";

/**
 * Where the client's files (web/) are: packaged with the extension, or in
 * the repo, when it's run from there.
 * @param {vscode.Uri} extension
 */
export function clientFolder(extension) {
    const packaged = vscode.Uri.joinPath(extension, "web");
    return existsSync(packaged.fsPath) ? packaged : vscode.Uri.joinPath(extension, "..", "web");
}

/**
 * @param {vscode.Uri} extension
 * @returns {vscode.WebviewOptions}
 */
export function pageOptions(extension) {
    return {enableScripts: true, localResourceRoots: [extension, clientFolder(extension)]};
}

/**
 * @param {vscode.Webview} webview
 * @param {vscode.Uri} extension
 * @param {boolean} panel whether it's in the panel, not an editor tab
 */
export function pageHTML(webview, extension, panel) {
    const client = clientFolder(extension);
    /** @param {vscode.Uri} base @param {string} path */
    const uri = (base, path) => String(webview.asWebviewUri(vscode.Uri.joinPath(base, path)));
    const nonce = randomBytes(16).toString("base64");
    const imports = {
        "@console/": `${uri(client, "src")}/`,
        lit: uri(client, "vendor/lit.js"),
        "@vendor/codemirror": uri(client, "vendor/codemirror.js"),
        "@vendor/xterm": uri(client, "vendor/xterm.js"),
    };
    // Styles are inline too: CodeMirror's, and those of output's colors.
    const policy = `default-src 'none'; script-src 'nonce-${nonce}' ${webview.cspSource}; style-src 'unsafe-inline' ${webview.cspSource}; img-src data:; font-src ${webview.cspSource}`;
    return `<!DOCTYPE html>
<html lang="en" class="themed ${panel ? "panel" : ""}">
<head>
<meta charset="UTF-8">
<meta http-equiv="Content-Security-Policy" content="${policy}">
<link rel="stylesheet" href="${uri(client, "vendor/xterm.css")}">
<link rel="stylesheet" href="${uri(client, "static/app.css")}">
<link rel="stylesheet" href="${uri(extension, "webview/theme.css")}">
<script type="importmap" nonce="${nonce}">${JSON.stringify({imports})}</script>
<script type="module" nonce="${nonce}" src="${uri(extension, "webview/main.js")}"></script>
</head>
<body></body>
</html>`;
}
