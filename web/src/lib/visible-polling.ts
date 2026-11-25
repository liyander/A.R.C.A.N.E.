/** Poll once on mount and on return to a visible tab, without overlapping requests. */
export function startVisiblePolling(load: () => Promise<void>, intervalMs: number): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let active = true;
  let running = false;

  async function refresh() {
    if (!active || document.hidden || running) return;
    running = true;
    try {
      await load();
    } finally {
      running = false;
      if (active && !document.hidden) timer = setTimeout(tick, intervalMs);
    }
  }

  function tick() {
    void refresh().catch(() => {
      // The caller handles its own error state. The next tick retries.
    });
  }

  function onVisibilityChange() {
    clearTimeout(timer);
    if (!document.hidden) tick();
  }

  document.addEventListener("visibilitychange", onVisibilityChange);
  tick();
  return () => {
    active = false;
    clearTimeout(timer);
    document.removeEventListener("visibilitychange", onVisibilityChange);
  };
}
