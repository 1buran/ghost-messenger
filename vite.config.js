import fs from "node:fs";
import path from "node:path";
import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";
import * as lucide from "lucide";

const ICON_CSS = "ghost-icons.css";
const ICON_CLASS = /(?:^|\s)(gi-[a-z0-9-]+)(?=\s|$)/g;
const CLASS_ATTR = /class="([^"]*)"/g;
const GO_FILE_ICON = /return "(file(?:-[a-z0-9]+)?)"/g;
const ICON_DIRS = ["templates", "htmlpart/parts"];

const componentName = (name) => name.replace(/(^|-)([a-z0-9])/g, (_, __, ch) => ch.toUpperCase());
const escapeXML = (value) => String(value).replaceAll("&", "&amp;").replaceAll('"', "&quot;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");

function renderNode([tag, attrs, children]) {
  const rendered = Object.entries(attrs ?? {})
    .map(([name, value]) => ` ${name}="${escapeXML(value)}"`)
    .join("");
  if (!children?.length) return `<${tag}${rendered}/>`;
  return `<${tag}${rendered}>${children.map(renderNode).join("")}</${tag}>`;
}

function collectIcons(root) {
  const icons = new Map();
  const add = (key) => {
    const thin = key.endsWith("-thin");
    const name = thin ? key.slice(0, -5) : key;
    if (!/^[a-z0-9-]+$/.test(name)) return;
    icons.set(key, { name, strokeWidth: thin ? 1.5 : 2 });
  };
  for (const dir of ICON_DIRS) {
    const full = path.resolve(root, dir);
    for (const file of fs.readdirSync(full)) {
      if (!file.endsWith(".html")) continue;
      const html = fs.readFileSync(path.join(full, file), "utf8");
      for (const attribute of html.matchAll(CLASS_ATTR)) {
        for (const match of attribute[1].matchAll(ICON_CLASS)) add(match[1].slice(3));
      }
    }
  }
  // htmlpart.FileIcon returns the icon names used by FILE cards.
  const htmlpart = fs.readFileSync(path.resolve(root, "htmlpart/htmlpart.go"), "utf8");
  for (const match of htmlpart.matchAll(GO_FILE_ICON)) add(match[1]);
  return icons;
}

function iconMask({ name, strokeWidth }) {
  const node = lucide[componentName(name)];
  if (!Array.isArray(node)) throw new Error(`unknown Lucide icon: ${name}`);
  const body = node.map(renderNode).join("");
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="${strokeWidth}" stroke-linecap="round" stroke-linejoin="round">${body}</svg>`;
  return `url("data:image/svg+xml,${encodeURIComponent(svg)}")`;
}

function iconMasks() {
  let root = process.cwd();
  return {
    name: "ghost-icon-masks",
    configResolved(config) {
      root = config.root;
    },
    generateBundle() {
      const rules = [...collectIcons(root).entries()]
        .sort(([left], [right]) => left.localeCompare(right))
        .map(([key, icon]) => `.gi-${key}{--gi:${iconMask(icon)}}`);
      const source = [`/* @license lucide - ISC */`, ...rules, ""].join("\n");
      this.emitFile({ type: "asset", fileName: ICON_CSS, source });
    },
  };
}

// The bot web SDK (static/src/sdk.js) is a second IIFE bundle included with the
// page by head.html, so the main ghost.js stays free of chart code and future
// bot components share one file. `vite build --mode sdk` builds it into the
// same static/dist directory without touching the main assets.
const mainConfig = {
  plugins: [tailwindcss(), iconMasks()],
  build: {
    outDir: "static/dist",
    lib: {
      entry: "static/src/main.js",
      formats: ["iife"],
      name: "ghost",
      fileName: () => "ghost.js",
    },
    rollupOptions: {
      // htmx compiles `hx-trigger` filters (e.g. `keyup[keyCode==13]`) with a
      // direct `eval`, so rolldown's EVAL check fires on upstream code we
      // cannot change. Silencing it only for htmx keeps the check active for
      // our own sources.
      onLog(level, log, defaultHandler) {
        const entry = typeof log === "function" ? log() : log;
        if (entry?.code === "EVAL" && entry.id?.includes("node_modules/htmx.org")) return;
        defaultHandler(level, log);
      },
      output: {
        assetFileNames: "ghost.[ext]",
      },
    },
  },
};

const sdkConfig = {
  build: {
    outDir: "static/dist",
    emptyOutDir: false,
    lib: {
      entry: "static/src/sdk.js",
      formats: ["iife"],
      name: "GhostBotSDK",
      fileName: () => "sdk.js",
    },
  },
};

export default defineConfig(({ mode }) => (mode === "sdk" ? sdkConfig : mainConfig));
