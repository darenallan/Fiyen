import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// Port fixe (strictPort), comme les autres fronts : l'origine doit figurer
// dans CORS_ORIGINS de l'API. En développement, /api et /uploads passent par
// le proxy : même origine, pas de CORS à régler pour le site.
export default defineConfig({
  plugins: [react()],
  // Chemins relatifs : l'APK sert les fichiers depuis sa propre racine.
  base: './',
  server: {
    port: 5178,
    strictPort: true,
    proxy: {
      '/api': 'http://localhost:8091',
      '/uploads': 'http://localhost:8091',
    },
  },
})
