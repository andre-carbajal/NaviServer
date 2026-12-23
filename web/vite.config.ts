import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    chunkSizeWarningLimit: 1000,
  },
  server: {
    port: 5173,
    proxy: {
      '/api/docs': {
        target: 'http://localhost:23009',
        changeOrigin: true,
      },
      '/api/openapi.yaml': {
        target: 'http://localhost:23009',
        changeOrigin: true,
      },
    },
  },
});
