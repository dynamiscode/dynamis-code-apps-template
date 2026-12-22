import { definePlugin } from 'nitro'
import { createPublicIngressHandler } from './public-ingress'
import { initializePublicLimits } from './public-limit'

export default definePlugin((app) => {
  initializePublicLimits(process.env)
  const next = app.fetch.bind(app)
  const handle = createPublicIngressHandler({ next, env: process.env })
  app.fetch = (request) => handle(request)
})
