import { defineConfig } from 'vite'
import { devtools } from '@tanstack/devtools-vite'
import { tanstackStart } from '@tanstack/react-start/plugin/vite'
import { nitro } from 'nitro/vite'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  // DEV-01: devtools plugin first per @tanstack/devtools-vite README; plugin itself is serve/dev-mode only.
  plugins: [devtools(), tanstackStart(), nitro({ plugins: ['./src/server/public-ingress-plugin.ts', './src/server/host-guard.ts'] }), tailwindcss(), react()],
})
