import { sveltekit } from "@sveltejs/kit/vite";
import { defineConfig } from "vite-plus";

export default defineConfig({
  plugins: [sveltekit()],
  server: {
    proxy: {
      "/api": process.env.INFRALINK_API_ORIGIN ?? "http://127.0.0.1:8780",
    },
  },
});
