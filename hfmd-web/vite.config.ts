import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  build: {
    // 构建产物直接输出到后端源码目录，供 Go 内嵌到二进制
    outDir: '../internal/web',
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    proxy: {
      // 开发环境将 /api 请求转发到 Go 后端
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
});
