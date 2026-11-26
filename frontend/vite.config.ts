import { defineConfig } from "vite"
import react from "@vitejs/plugin-react"
import tailwindcss from "@tailwindcss/vite"
import wails from "@wailsio/runtime/plugins/vite"
import path from "node:path"

// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "src"),
      "@bindings": path.resolve(import.meta.dirname, "bindings"),
    },
  },
  plugins: [react(), tailwindcss(), wails("./bindings")],
  build: {
    // The bundle is embedded in accountant.exe and loaded from disk, never over
    // a network, so Vite's 500 kB warning for web pages does not apply.
    chunkSizeWarningLimit: 2048,
  },
  test: {
    // A relative root keeps the working directory's spelling: Vitest upper-cases
    // an absolute root's drive letter, and when that differs from the path the
    // command started from (a VS Code terminal on "c:\"), Node loads Vitest twice
    // and every suite fails with "Cannot read properties of undefined".
    root: ".",
    // Pure helpers only: formatting, masking and label mapping.
    include: ["src/**/*.test.ts"],
    environment: "node",
  },
})
