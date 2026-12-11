import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "CLOUDPULSE_");
  return {
    plugins: [react()],
    server: {
      strictPort: true,
      proxy: { "/api": env.CLOUDPULSE_API_PROXY || "http://127.0.0.1:8080" },
    },
  };
});
