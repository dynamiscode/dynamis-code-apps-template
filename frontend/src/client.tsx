import { StrictMode, startTransition } from 'react'
import { hydrateRoot } from 'react-dom/client'
import { StartClient } from '@tanstack/react-start/client'
import { captureInvitationBeforeHydration } from './invitation-prehydration'

captureInvitationBeforeHydration()
startTransition(() => {
  hydrateRoot(document, <StrictMode><StartClient /></StrictMode>)
})
