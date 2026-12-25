import { defineConfig } from "vite";

const corsHeaders = {
  "Access-Control-Allow-Origin": "*",
  "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
  "Access-Control-Allow-Headers": "Content-Type",
};

export default defineConfig({
  server: {
    port: 4174,
    strictPort: true,
    headers: corsHeaders,
  },
  preview: {
    port: 4174,
    strictPort: true,
    headers: corsHeaders,
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
  },
});
