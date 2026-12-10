import { createFileRoute } from '@tanstack/react-router'
import { loadCurrentSession } from '../server/session'

export const Route = createFileRoute('/')({
  loader: () => loadCurrentSession(),
  component: Home,
})

function Home() {
  return <main><h1>Dynamis Code Apps Template</h1><p>TanStack Start frontend is running.</p></main>
}
