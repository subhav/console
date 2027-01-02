// Languages to color a file in (src/console/file-panel.js), by its extension, its
// name, or the program its #! line names. Loaded only when one is shown.
import {c, cpp, csharp, dart, java, kotlin, scala} from "@codemirror/legacy-modes/mode/clike";
import {cmake} from "@codemirror/legacy-modes/mode/cmake";
import {css, less, sCSS} from "@codemirror/legacy-modes/mode/css";
import {diff} from "@codemirror/legacy-modes/mode/diff";
import {dockerFile} from "@codemirror/legacy-modes/mode/dockerfile";
import {go} from "@codemirror/legacy-modes/mode/go";
import {haskell} from "@codemirror/legacy-modes/mode/haskell";
import {html, xml} from "@codemirror/legacy-modes/mode/xml";
import {javascript, json, typescript} from "@codemirror/legacy-modes/mode/javascript";
import {lua} from "@codemirror/legacy-modes/mode/lua";
import {perl} from "@codemirror/legacy-modes/mode/perl";
import {powerShell} from "@codemirror/legacy-modes/mode/powershell";
import {properties} from "@codemirror/legacy-modes/mode/properties";
import {protobuf} from "@codemirror/legacy-modes/mode/protobuf";
import {python} from "@codemirror/legacy-modes/mode/python";
import {ruby} from "@codemirror/legacy-modes/mode/ruby";
import {rust} from "@codemirror/legacy-modes/mode/rust";
import {shell} from "@codemirror/legacy-modes/mode/shell";
import {standardSQL} from "@codemirror/legacy-modes/mode/sql";
import {swift} from "@codemirror/legacy-modes/mode/swift";
import {toml} from "@codemirror/legacy-modes/mode/toml";
import {yaml} from "@codemirror/legacy-modes/mode/yaml";

export const modes = {
    c, h: c, cc: cpp, cpp, cxx: cpp, hh: cpp, hpp: cpp, cs: csharp, dart, java, kt: kotlin, scala,
    cmake, "cmakelists.txt": cmake,
    css, less, scss: sCSS,
    diff, patch: diff,
    dockerfile: dockerFile,
    go, hs: haskell,
    html, htm: html, xml, svg: xml, xaml: xml, csproj: xml,
    js: javascript, cjs: javascript, mjs: javascript, jsx: javascript, node: javascript,
    ts: typescript, mts: typescript, cts: typescript, tsx: typescript,
    json, jsonc: json,
    lua, pl: perl, pm: perl, perl, ps1: powerShell, proto: protobuf,
    ini: properties, conf: properties, cfg: properties, properties, ".gitconfig": properties, service: properties,
    py: python, pyi: python, python,
    rb: ruby, ruby, rakefile: ruby, gemfile: ruby,
    rs: rust,
    sh: shell, bash: shell, zsh: shell, fish: shell, osh: shell, ysh: shell, ksh: shell, dash: shell,
    ".bashrc": shell, ".profile": shell, ".zshrc": shell, ".bash_profile": shell, pkgbuild: shell,
    sql: standardSQL, swift, toml, yml: yaml, yaml,
};
