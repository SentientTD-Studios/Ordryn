// How someone acted: directly, or through their local AI agent (a local agent
// key acting as them). The server marks the latter "local_agent".
export const VIA_LOCAL_AGENT = 'local_agent'

export const VIA_AGENT_LABEL = 'via AI agent'

export function isViaAgent(via?: string | null): boolean {
  return via === VIA_LOCAL_AGENT
}

/** The via mark of a history event: its actor_via, or the via in its metadata. */
export function eventVia(ev: { actor_via?: string; metadata?: Record<string, unknown> }): string {
  if (ev.actor_via) return ev.actor_via
  const via = ev.metadata?.via
  return typeof via === 'string' ? via : ''
}

/** "Ada (via AI agent)" for something Ada's local AI agent did; the name alone otherwise. */
export function actorWithVia(name: string | undefined | null, via?: string | null): string {
  const n = (name || '').trim()
  if (!n || !isViaAgent(via)) return n
  return `${n} (${VIA_AGENT_LABEL})`
}
