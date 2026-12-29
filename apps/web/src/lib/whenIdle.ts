/** Runs `task` once the browser is idle. Returns a cleanup that cancels a task that has not started. */
export function whenIdle(task: () => void): () => void {
  if (typeof window.requestIdleCallback === 'function') {
    const id = window.requestIdleCallback(task, { timeout: 5000 })
    return () => window.cancelIdleCallback(id)
  }
  // Safari has no requestIdleCallback
  const id = window.setTimeout(task, 2000)
  return () => window.clearTimeout(id)
}
