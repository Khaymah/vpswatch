import { writeFileSync } from "node:fs";
import { resolve } from "node:path";
import react from "@vitejs/plugin-react";
import { defineConfig, type Plugin } from "vite";

const outDir = resolve(import.meta.dirname, "../internal/web/dist");

const keepGitkeep = (): Plugin => ({
  name: "keep-gitkeep",
  apply: "build",
  closeBundle() {
    writeFileSync(resolve(outDir, ".gitkeep"), "");
  },
});

export default defineConfig({
  plugins: [react(), keepGitkeep()],
  build: { outDir, emptyOutDir: true, sourcemap: false, assetsInlineLimit: 0, target: "es2022" },
  server: { proxy: { "/api": "http://127.0.0.1:8080" } },
});
