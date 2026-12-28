import path from "node:path";

import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";

const env = loadEnv("development", path.resolve(import.meta.dirname, ".."), [
  "BUSBOARD_LISTEN",
  "VITE_PORT",
]);
const listen = (env.BUSBOARD_LISTEN || ":8080").replace(/^:/, "127.0.0.1:");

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
    port: Number(env.VITE_PORT || 5173),
    strictPort: true,
    proxy: {
      "/api": process.env.BUSBOARD_DEV_API ?? `http://${listen}`,
    },
  },
});
