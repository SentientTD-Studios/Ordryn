<script setup lang="ts">
import { ref, watch } from 'vue'
import { api } from '@/api/client'
import { APIError, type Project } from '@/api/types'
import { useToast } from '@/composables/useToast'

// Whether members may point an AI agent on their own computer (a local agent key)
// at this project. AI agent members of the project are managed above and aren't affected.
const props = defineProps<{ project: Project }>()
const emit = defineEmits<{ changed: [] }>()

const { push } = useToast()
const enabled = ref(props.project.local_agents_enabled !== false)
const saving = ref(false)

watch(
  () => props.project.local_agents_enabled,
  (v) => {
    enabled.value = v !== false
  },
)

async function toggle() {
  const next = enabled.value
  saving.value = true
  try {
    const updated = await api.updateProject(props.project.id, { local_agents_enabled: next })
    enabled.value = updated.local_agents_enabled !== false
    push(next ? 'Local AI agents allowed on this project.' : 'Local AI agents turned off for this project.', 'success')
    emit('changed')
  } catch (err) {
    enabled.value = !next
    push(err instanceof APIError ? err.message : 'Could not change the local AI agent setting', 'error')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="mt-4 pt-3 border-top">
    <h5 class="h6 mb-2">Members' local AI agents</h5>
    <div class="form-check form-switch mb-1">
      <input
        id="project-local-agents"
        v-model="enabled"
        class="form-check-input"
        type="checkbox"
        :disabled="saving || project.archived"
        @change="toggle"
      />
      <label class="form-check-label" for="project-local-agents">
        Let members use their own AI agents on this project
      </label>
    </div>
    <p class="form-text mb-0">
      Members can connect an AI agent on their own computer (Claude Code, Codex, a script) with a local agent key.
      Turning this off keeps every member's agent out of this project, including keys they already made. To allow
      only some roles, use the <strong>Use local AI agents</strong> permission on the Roles tab. The AI agents above
      aren't affected.
    </p>
  </section>
</template>
