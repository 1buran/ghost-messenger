import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [tailwindcss()],
  define: {
    __APP_VERSION__: JSON.stringify(new Date().toISOString().replace(/[-T:]/g, "").split(".")[0]),
  },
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
