// Build of the web UI. In development, /api is forwarded to the Go program.
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  server: {
    host: "localhost",
    port: 5190,
    strictPort: true,
    fs: { allow: [".."] },
    proxy: { "/api": { target: "http://127.0.0.1:8090", changeOrigin: true, ws: true, headers: { origin: "http://127.0.0.1:8090" } } },
  },
  build: { manifest: true, emptyOutDir: true, target: "es2023" },
});
