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
      output: {
        assetFileNames: "ghost.[ext]",
      },
    },
  },
});
