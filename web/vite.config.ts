import path from "node:path";

import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  build: {
    license: { fileName: "THIRD_PARTY_NOTICES.md" },
  },
  plugins: [tanstackRouter({ target: "react" }), react(), tailwindcss()],
  resolve: {
    alias: {
      "@components": path.resolve(import.meta.dirname, "./src/components"),
      "@lib": path.resolve(import.meta.dirname, "./src/lib"),
    },
  },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": process.env.BUSBOARD_DEV_API ?? "http://127.0.0.1:8080",
    },
  },
});
