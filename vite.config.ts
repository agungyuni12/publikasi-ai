import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', '')
  const proxyTarget = env.VITE_API_PROXY || 'http://localhost:8080'

  return {
    plugins: [react()],
    server: {
      proxy: {
        '/api': proxyTarget,
        '/health': proxyTarget,
        '/files': proxyTarget,
      },
    },
  }
})
