import { createFileRoute } from '@tanstack/react-router'

export const Route = createFileRoute('/')({
  component: Home,
})

function Home() {
  return (
    <>
      <h1>Dynamis Code Apps Template</h1>
      <p>TanStack Start frontend is running.</p>
    </>
  )
}
