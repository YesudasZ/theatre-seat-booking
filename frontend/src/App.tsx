import HealthStatus from './HealthStatus.tsx'

function App() {
  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-8 px-6 py-12 text-center">
      <div>
        <h1 className="text-4xl font-semibold tracking-tight text-stone-900 sm:text-5xl">Matinee</h1>
        <p className="mt-3 text-stone-600">The booking screens are on their way.</p>
      </div>
      <HealthStatus />
    </main>
  )
}

export default App
