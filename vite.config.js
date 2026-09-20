import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [tailwindcss()],
  build: {
    outDir: "ghost/static/dist",
    lib: {
      entry: "ghost/static/src/main.js",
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
});
