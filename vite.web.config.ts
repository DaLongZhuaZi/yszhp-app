import { defineConfig } from "vite";

export default defineConfig({
  define: {
    "import.meta.env.VITE_RUNTIME": JSON.stringify("web"),
  },
  build: {
    outDir: "dist-web",
    emptyOutDir: true,
  },
});
