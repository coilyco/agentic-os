// The home screen's wording as one script, for the closed-app refresh (COI-4940).
import { defineConfig } from "vite";

export default defineConfig({
  publicDir: false,
  build: {
    lib: { entry: "src/lib/home-words.ts", name: "treehouseWords", formats: ["iife"], fileName: () => "home-words.js" },
    outDir: "../aterm-android/plugins/tauri-plugin-homewidgets/android/src/main/assets",
    emptyOutDir: true,
  },
});
