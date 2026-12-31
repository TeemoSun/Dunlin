import react from '@vitejs/plugin-react';
import type { ProxyOptions } from 'vite';
import { defineConfig } from 'vitest/config';

const apiTarget = process.env.VITE_API_TARGET ?? 'http://127.0.0.1:8080';

// The browser talks to the Vite origin. The backend enforces a same-origin
// Origin/Referer check on every unsafe method, so the dev proxy presents the
// backend's own origin on proxied requests; otherwise every POST would be
// rejected during development. The session cookie is still stored for the
// Vite origin by the browser and forwarded unchanged.
const apiProxy: ProxyOptions = {
  target: apiTarget,
  changeOrigin: true,
  // The terminal WebSocket is proxied in development too. The backend rejects a
  // WebSocket whose Origin is not the deployment origin, so the upgrade
  // request's Origin is rewritten to the backend target as well.
  ws: true,
  configure(proxy) {
    proxy.on('proxyReq', (proxyReq) => {
      proxyReq.setHeader('origin', apiTarget);
      proxyReq.setHeader('referer', `${apiTarget}/`);
    });
    proxy.on('proxyReqWs', (proxyReq) => {
      proxyReq.setHeader('origin', apiTarget);
    });
  },
};

export default defineConfig({
  plugins: [react()],
  base: '/',
  server: {
    proxy: {
      '/api': apiProxy,
      '/healthz': { target: apiTarget, changeOrigin: true },
    },
  },
  preview: {
    proxy: {
      '/api': apiProxy,
      '/healthz': { target: apiTarget, changeOrigin: true },
    },
  },
  build: {
    target: 'es2022',
  },
  test: {
    environment: 'jsdom',
    environmentOptions: {
      jsdom: {
        url: 'http://localhost/',
      },
    },
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    restoreMocks: true,
    clearMocks: true,
    include: ['src/**/*.test.{ts,tsx}'],
  },
});
