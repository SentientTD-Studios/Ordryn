<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '@/api/client'
import type { AdminSettings, AdminSettingsPatch, SiteMode } from '@/api/types'
import { APIError } from '@/api/types'
import { useAuth } from '@/composables/useAuth'
import { useSite } from '@/composables/useSite'
import { useToast } from '@/composables/useToast'
import { useConfirm } from '@/composables/useConfirm'
import TimezoneSelect from '@/components/TimezoneSelect.vue'
import AdminSubnav from '@/components/AdminSubnav.vue'
import AdminMaintenanceCard from '@/components/AdminMaintenanceCard.vue'
import AdminBackupsCard from '@/components/AdminBackupsCard.vue'
import RichBody from '@/components/RichBody.vue'
import GuestPolicyCard from '@/components/GuestPolicyCard.vue'
import { clearProjectCeremoniesCache } from '@/composables/useProjectCeremonies'

const toast = useToast()
const { askConfirm } = useConfirm()
const { refresh: refreshSite, isCompanyMode } = useSite()
// Site settings managers who aren't admins can't change the site mode or what the
// User role may create.
const { hasPermission } = useAuth()
const isAdmin = computed(() => hasPermission('admin'))
const siteModeChoice = ref<SiteMode>('multi')
const siteModeBusy = ref(false)
const busy = ref(false)
const emailBusy = ref(false)
const mailgunApiKeyInput = ref('')
const smtpPasswordInput = ref('')
const githubOAuthSecretInput = ref('')
const githubBusy = ref(false)
const imageBusy = ref(false)
const imageTestBusy = ref(false)
const imageTestResult = ref<{ ok: boolean; message: string } | null>(null)
const s3SecretInput = ref('')
const settings = reactive<AdminSettings>({
  site_name: '',
  default_timezone: 'UTC',
  show_changelog: true,
  site_version: '',
  enable_registration: true,
  invite_only: false,
  enable_join_requests: false,
  allow_user_invites: false,
  members_can_create_projects: true,
  members_can_create_organizations: true,
  members_can_use_local_agents: true,
  members_can_add_project_agents: true,
  site_mode: 'multi',
  company_home: '',
  site_mode_locked: false,
  user_invite_limit: 5,
  invite_expiration_days: 7,
  max_description_length: 20000,
  max_comment_length: 20000,
  trash_retention_days: 30,
  attachments_enabled: false,
  ceremonies: { refinement: false, retro: false, standup: false },
  attachment_max_bytes: 5 * 1024 * 1024,
  meta_description: '',
  enable_global_announcement: false,
  global_announcement_text: '',
  enable_api: false,
  enable_inbound_webhooks: false,
  email_provider: '',
  email_from_address: '',
  email_from_name: '',
  email_mailgun_domain: '',
  email_mailgun_api_key_set: false,
  email_smtp_host: '',
  email_smtp_port: 587,
  email_smtp_username: '',
  email_smtp_password_set: false,
  email_smtp_tls: true,
  email_audit_retention_days: 7,
  notification_emails_enabled: false,
  audit_retention_days: 0,
  github_oauth_client_id: '',
  github_oauth_client_secret_set: false,
  github_oauth_configured: false,
  image_hosting_provider: '',
  image_max_bytes: 5 * 1024 * 1024,
  image_s3_endpoint: '',
  image_s3_region: '',
  image_s3_bucket: '',
  image_s3_access_key: '',
  image_s3_secret_key_set: false,
  image_s3_public_url: '',
  image_s3_force_path_style: true,
  image_local_path: 'data/uploads',
})

// The admin sets the attachment limit in MB; the API stores bytes.
const attachmentMaxMb = computed({
  get: () => Math.round((settings.attachment_max_bytes / (1024 * 1024)) * 10) / 10,
  set: (mb: number) => {
    settings.attachment_max_bytes = Math.round((Number(mb) || 0) * 1024 * 1024)
  },
})

async function load() {
  try {
    const s = await api.getAdminSettings()
    Object.assign(settings, s)
    siteModeChoice.value = s.site_mode
    mailgunApiKeyInput.value = ''
    smtpPasswordInput.value = ''
    githubOAuthSecretInput.value = ''
    s3SecretInput.value = ''
  } catch (err) {
    toast.push(err instanceof APIError ? err.message : 'Failed to load admin data', 'error')
  }
}

async function saveSettings() {
  busy.value = true
  try {
    const saved = await api.patchAdminSettings({
      site_name: settings.site_name,
      default_timezone: settings.default_timezone,
      ...(settings.site_mode === 'company' ? { company_home: settings.company_home } : {}),
      show_changelog: settings.show_changelog,
      enable_registration: settings.enable_registration,
      invite_only: settings.invite_only,
      enable_join_requests: settings.enable_join_requests,
      allow_user_invites: settings.allow_user_invites,
      ...(isAdmin.value
        ? {
            members_can_create_projects: settings.members_can_create_projects,
            members_can_create_organizations: settings.members_can_create_organizations,
            members_can_use_local_agents: settings.members_can_use_local_agents,
            members_can_add_project_agents: settings.members_can_add_project_agents,
          }
        : {}),
      user_invite_limit: settings.user_invite_limit,
      invite_expiration_days: settings.invite_expiration_days,
      max_description_length: settings.max_description_length,
      max_comment_length: settings.max_comment_length,
      trash_retention_days: settings.trash_retention_days,
      attachments_enabled: settings.attachments_enabled,
      ceremonies: { ...settings.ceremonies },
      attachment_max_bytes: settings.attachment_max_bytes,
      meta_description: settings.meta_description,
      enable_global_announcement: settings.enable_global_announcement,
      global_announcement_text: settings.global_announcement_text,
      enable_api: settings.enable_api,
      enable_inbound_webhooks: settings.enable_inbound_webhooks,
    })
    Object.assign(settings, saved)
    clearProjectCeremoniesCache()
    await refreshSite()
    toast.push('Settings saved', 'success')
  } catch (err) {
    toast.push(err instanceof APIError ? err.message : 'Save failed', 'error')
  } finally {
    busy.value = false
  }
}

async function saveEmailSettings() {
  emailBusy.value = true
  try {
    const payload: AdminSettingsPatch = {
      email_provider: settings.email_provider || '',
      email_from_address: settings.email_from_address,
      email_from_name: settings.email_from_name,
      email_mailgun_domain: settings.email_mailgun_domain,
      email_smtp_host: settings.email_smtp_host,
      email_smtp_port: settings.email_smtp_port,
      email_smtp_username: settings.email_smtp_username,
      email_smtp_tls: settings.email_smtp_tls,
      email_audit_retention_days: settings.email_audit_retention_days,
      notification_emails_enabled: settings.notification_emails_enabled,
    }
    if (mailgunApiKeyInput.value !== '') {
      payload.email_mailgun_api_key = mailgunApiKeyInput.value
    }
    if (smtpPasswordInput.value !== '') {
      payload.email_smtp_password = smtpPasswordInput.value
    }
    const saved = await api.patchAdminSettings(payload)
    Object.assign(settings, saved)
    mailgunApiKeyInput.value = ''
    smtpPasswordInput.value = ''
    toast.push('Email settings saved', 'success')
  } catch (err) {
    toast.push(err instanceof APIError ? err.message : 'Save failed', 'error')
  } finally {
    emailBusy.value = false
  }
}

async function saveGitHubOAuthSettings() {
  githubBusy.value = true
  try {
    const payload: AdminSettingsPatch = {
      github_oauth_client_id: settings.github_oauth_client_id,
    }
    if (githubOAuthSecretInput.value !== '') {
      payload.github_oauth_client_secret = githubOAuthSecretInput.value
    }
    const saved = await api.patchAdminSettings(payload)
    Object.assign(settings, saved)
    githubOAuthSecretInput.value = ''
    await refreshSite()
    toast.push('GitHub OAuth settings saved', 'success')
  } catch (err) {
    toast.push(err instanceof APIError ? err.message : 'Save failed', 'error')
  } finally {
    githubBusy.value = false
  }
}

const imageMaxMB = computed({
  get() {
    const n = Number(settings.image_max_bytes) || 5 * 1024 * 1024
    if (n >= 1 && n <= 50) return n
    return Math.max(1, Math.round(n / (1024 * 1024)))
  },
  set(v: number) {
    const mb = Math.min(50, Math.max(1, Number(v) || 1))
    settings.image_max_bytes = mb * 1024 * 1024
  },
})

function imageHostingFormPayload(): AdminSettingsPatch {
  const mb = Math.min(50, Math.max(1, Number(imageMaxMB.value) || 1))
  settings.image_max_bytes = mb * 1024 * 1024
  const payload: AdminSettingsPatch = {
    image_hosting_provider: settings.image_hosting_provider || '',
    image_max_bytes: settings.image_max_bytes,
    image_s3_endpoint: (settings.image_s3_endpoint || '').trim(),
    image_s3_region: (settings.image_s3_region || '').trim(),
    image_s3_bucket: (settings.image_s3_bucket || '').trim(),
    image_s3_access_key: (settings.image_s3_access_key || '').trim(),
    image_s3_public_url: (settings.image_s3_public_url || '').trim(),
    image_s3_force_path_style: !!settings.image_s3_force_path_style,
    image_local_path: (settings.image_local_path || '').trim(),
  }
  const secret = s3SecretInput.value.trim()
  if (secret !== '') {
    payload.image_s3_secret_key = secret
  }
  return payload
}

async function saveImageHostingSettings() {
  imageBusy.value = true
  try {
    const saved = await api.patchAdminSettings(imageHostingFormPayload())
    Object.assign(settings, saved)
    s3SecretInput.value = ''
    await refreshSite()
    toast.push('Image hosting settings saved', 'success')
  } catch (err) {
    toast.push(err instanceof APIError ? err.message : 'Save failed', 'error')
  } finally {
    imageBusy.value = false
  }
}

async function testImageHosting() {
  imageTestBusy.value = true
  imageTestResult.value = null
  try {
    const result = await api.testImageHosting(imageHostingFormPayload())
    imageTestResult.value = { ok: result.ok, message: result.message }
    toast.push(result.message, result.ok ? 'success' : 'error')
  } catch (err) {
    const message = err instanceof APIError ? err.message : 'Connection test failed'
    imageTestResult.value = { ok: false, message }
    toast.push(message, 'error')
  } finally {
    imageTestBusy.value = false
  }
}

const siteModeLabels: Record<SiteMode, string> = {
  multi: 'Multi-user',
  company: 'Company',
}

async function saveSiteMode() {
  if (siteModeChoice.value === settings.site_mode) return
  const ok = await askConfirm({
    title: `Switch to ${siteModeLabels[siteModeChoice.value]} mode?`,
    message: 'You can change the mode again until the first project or organization is created. After that it is permanent.',
    confirmLabel: 'Switch mode',
  })
  if (!ok) return
  siteModeBusy.value = true
  try {
    const saved = await api.patchAdminSettings({ site_mode: siteModeChoice.value })
    Object.assign(settings, saved)
    siteModeChoice.value = saved.site_mode
    await refreshSite()
    toast.push(`Site mode set to ${siteModeLabels[saved.site_mode]}`, 'success')
  } catch (err) {
    siteModeChoice.value = settings.site_mode
    toast.push(err instanceof APIError ? err.message : 'Could not change site mode', 'error')
  } finally {
    siteModeBusy.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="container mt-3">
    <AdminSubnav />
    <h1>Admin</h1>
    <AdminMaintenanceCard v-if="isAdmin" />
    <div v-if="isAdmin" class="card mb-4" :class="{ 'border-primary': !settings.site_mode_locked }">
      <div class="card-header d-flex justify-content-between align-items-center">
        <h2 class="h5 mb-0">Site mode</h2>
        <span v-if="settings.site_mode_locked" class="badge text-bg-secondary">
          <i class="bi bi-lock-fill" /> Locked
        </span>
      </div>
      <div class="card-body">
        <template v-if="settings.site_mode_locked">
          <p class="mb-1"><strong>{{ siteModeLabels[settings.site_mode] }}</strong></p>
          <p class="text-muted small mb-0">
            The mode is permanent because this site already has projects or organizations. Changing it would
            mean merging organizations and their roles, which can't be done safely.
          </p>
        </template>
        <form v-else @submit.prevent="saveSiteMode">
          <p class="small mb-3">
            Choose how this site is organized <strong>before creating any projects or organizations</strong>.
            After the first one exists, the mode is permanent.
          </p>
          <div class="form-check mb-2">
            <input id="site-mode-multi" v-model="siteModeChoice" class="form-check-input" type="radio" value="multi" />
            <label class="form-check-label" for="site-mode-multi">
              <span class="fw-semibold">Multi-user</span>
              <span class="d-block small text-muted">
                Independent people and groups share the site. Anyone allowed to can create their own organizations.
              </span>
            </label>
          </div>
          <div class="form-check mb-3">
            <input id="site-mode-company" v-model="siteModeChoice" class="form-check-input" type="radio" value="company" />
            <label class="form-check-label" for="site-mode-company">
              <span class="fw-semibold">Company</span>
              <span class="d-block small text-muted">
                The site is one company. Everyone joins it automatically, every project belongs to it, and admins
                create teams inside it.
              </span>
            </label>
          </div>
          <button
            class="btn btn-primary"
            type="submit"
            :disabled="siteModeBusy || siteModeChoice === settings.site_mode"
          >
            Save site mode
          </button>
        </form>
      </div>
    </div>
    <GuestPolicyCard v-if="isAdmin && isCompanyMode" />
    <div class="card mb-4">
      <div class="card-header"><h2 class="h5 mb-0">Site settings</h2></div>
      <div class="card-body">
        <form @submit.prevent="saveSettings">
          <div class="mb-3">
            <label class="form-label">Site name</label>
            <input v-model="settings.site_name" type="text" class="form-control" required />
          </div>
          <div class="mb-3">
            <label for="admin-default-timezone" class="form-label">Default timezone</label>
            <TimezoneSelect id="admin-default-timezone" v-model="settings.default_timezone" required />
          </div>
          <div class="mb-3">
            <label class="form-label">Meta description</label>
            <textarea v-model="settings.meta_description" class="form-control" rows="2" />
          </div>
          <div v-if="settings.site_mode === 'company'" class="mb-3">
            <label for="admin-company-home" class="form-label">Home page</label>
            <textarea
              id="admin-company-home"
              v-model="settings.company_home"
              class="form-control font-monospace"
              rows="8"
              maxlength="20000"
              aria-describedby="admin-company-home-help"
            />
            <div id="admin-company-home-help" class="form-text">
              Markdown shown to signed-in people who aren't on any project yet, such as a welcome message, who to ask
              for access, or links to company resources. Every task belongs to a project, so new people see this until
              a project is shared with them or their team.
            </div>
            <details v-if="settings.company_home.trim()" class="mt-2">
              <summary class="small">Preview</summary>
              <div class="card card-body mt-2"><RichBody :body="settings.company_home" /></div>
            </details>
          </div>
          <p v-if="settings.site_mode === 'company'" class="small mb-3">
            <span class="fw-semibold d-block">Accounts</span>
            <span class="text-muted">
              Company sites have no self-signup or invites. Admins, roles with "Manage people", and team managers create
              and deactivate accounts on the <RouterLink to="/people">People</RouterLink> page.
            </span>
          </p>
          <template v-else>
            <div class="form-check mb-2">
              <input id="admin-registration" v-model="settings.enable_registration" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-registration">Enable registration</label>
            </div>
            <div class="form-check mb-2">
              <input id="admin-invite-only" v-model="settings.invite_only" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-invite-only">Invite only</label>
            </div>
            <div class="form-check mb-2">
              <input id="admin-join-requests" v-model="settings.enable_join_requests" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-join-requests">Enable join requests</label>
            </div>
            <div class="form-check mb-2">
              <input id="admin-user-invites" v-model="settings.allow_user_invites" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-user-invites">Allow regular users to send invites</label>
            </div>
            <div v-if="settings.allow_user_invites" class="mb-3 ms-4">
              <label for="admin-user-invite-limit" class="form-label">User invite limit</label>
              <input
                id="admin-user-invite-limit"
                v-model.number="settings.user_invite_limit"
                type="number"
                class="form-control"
                style="max-width: 12rem"
                min="0"
              />
              <div class="form-text">Maximum number of invites each regular user can send.</div>
            </div>
            <div class="mb-3">
              <label for="admin-invite-expiration-days" class="form-label">Default invite expiration (days)</label>
              <input
                id="admin-invite-expiration-days"
                v-model.number="settings.invite_expiration_days"
                type="number"
                class="form-control"
                style="max-width: 12rem"
                min="0"
              />
              <div class="form-text">Days before a sent invite expires. Set to 0 for invites that never expire.</div>
            </div>
          </template>
          <p v-if="settings.site_mode === 'company'" class="small text-muted mb-3">
            Who can create projects and teams, and what everyone can do on projects shared with them, is set per role on
            <RouterLink to="/admin/site-roles">Site roles</RouterLink>.
          </p>
          <template v-else-if="isAdmin">
            <div class="form-check mb-2">
              <input id="admin-members-create-projects" v-model="settings.members_can_create_projects" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-members-create-projects">Allow regular users to create projects</label>
            </div>
            <div class="form-check mb-3">
              <input id="admin-members-create-orgs" v-model="settings.members_can_create_organizations" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-members-create-orgs">
                Allow regular users to create organizations
              </label>
              <div class="form-text">
                These apply to the User role. Admins can always create both, and you can give other roles
                these abilities on <RouterLink to="/admin/site-roles">Site roles</RouterLink>. Turning these off
                doesn't affect existing projects or organizations.
              </div>
            </div>
          </template>
          <fieldset v-if="isAdmin" class="mb-3">
            <legend class="h6 mb-2">AI agents</legend>
            <div class="form-check mb-2">
              <input id="admin-members-local-agents" v-model="settings.members_can_use_local_agents" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-members-local-agents">
                Allow {{ settings.site_mode === 'company' ? 'the User role' : 'regular users' }} to use local AI agents
              </label>
              <div class="form-text">
                Local agent keys let an AI tool on someone's own computer (Claude Code, Codex, Cursor…) work on their
                tasks as them. Turning this off stops existing keys right away.
              </div>
            </div>
            <div class="form-check">
              <input id="admin-members-project-agents" v-model="settings.members_can_add_project_agents" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-members-project-agents">
                Allow {{ settings.site_mode === 'company' ? 'the User role' : 'regular users' }} to add AI agents to projects they manage
              </label>
              <div class="form-text">
                Existing agents keep working, and managers can still pause or remove them. Admins always have both, and
                you can set these per role on <RouterLink to="/admin/site-roles">Site roles</RouterLink>.
              </div>
            </div>
          </fieldset>
          <div class="row g-3 mb-3">
            <div class="col-sm-6">
              <label for="admin-max-description" class="form-label">Max task description length</label>
              <input
                id="admin-max-description"
                v-model.number="settings.max_description_length"
                type="number"
                class="form-control"
                style="max-width: 12rem"
                min="500"
                max="100000"
                step="500"
              />
            </div>
            <div class="col-sm-6">
              <label for="admin-max-comment" class="form-label">Max comment length</label>
              <input
                id="admin-max-comment"
                v-model.number="settings.max_comment_length"
                type="number"
                class="form-control"
                style="max-width: 12rem"
                min="500"
                max="100000"
                step="500"
              />
            </div>
            <div class="form-text mt-1">Character limits for task descriptions and discussion comments (500–100,000, default 20,000).</div>
          </div>
          <div class="mb-3">
            <label for="admin-trash-retention" class="form-label">Keep deleted tasks in the trash for (days)</label>
            <input
              id="admin-trash-retention"
              v-model.number="settings.trash_retention_days"
              type="number"
              class="form-control"
              style="max-width: 8rem"
              min="1"
              max="365"
            />
            <div class="form-text">
              Deleted tasks can be restored from Trash until then, and are permanently deleted afterwards (1–365, default 30).
            </div>
          </div>
          <div class="mb-3">
            <div class="form-check mb-1">
              <input id="admin-attachments" v-model="settings.attachments_enabled" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-attachments">Allow file attachments on tasks</label>
            </div>
            <div class="d-flex align-items-center gap-2 ms-4">
              <label for="admin-attachment-max" class="form-label mb-0 small">Largest file (MB)</label>
              <input
                id="admin-attachment-max"
                v-model.number="attachmentMaxMb"
                type="number"
                class="form-control form-control-sm"
                style="max-width: 7rem"
                min="0.1"
                max="50"
                step="0.5"
                :disabled="!settings.attachments_enabled"
              />
            </div>
            <div class="form-text ms-4">
              Members who can edit a task can attach up to 20 files to it (0.1–50 MB each, default 5). Files are stored in the
              database, so larger limits grow its size and backups. Turning this off stops new uploads; files already attached
              stay downloadable. If a reverse proxy sits in front of the app, its upload limit must be at least this large.
            </div>
          </div>
          <fieldset class="mb-3">
            <legend class="form-label fw-semibold fs-6 mb-1">Team ceremonies</legend>
            <div class="form-check mb-1">
              <input id="admin-ceremony-standup" v-model="settings.ceremonies.standup" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-ceremony-standup">Standups</label>
            </div>
            <div class="form-check mb-1">
              <input
                id="admin-ceremony-refinement"
                v-model="settings.ceremonies.refinement"
                class="form-check-input"
                type="checkbox"
              />
              <label class="form-check-label" for="admin-ceremony-refinement">Backlog refinement</label>
            </div>
            <div class="form-check mb-1">
              <input id="admin-ceremony-retro" v-model="settings.ceremonies.retro" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="admin-ceremony-retro">Retrospectives</label>
            </div>
            <div class="form-text ms-4">
              Live, facilitator-driven sessions on kanban boards (refinement also adds the Needs Refinement / Refined flag
              on tasks). All are off by default. Each kanban project still opts in from its settings, and who can run each
              ceremony is a project role permission.
            </div>
          </fieldset>
          <div class="form-check mb-2">
            <input id="admin-changelog" v-model="settings.show_changelog" class="form-check-input" type="checkbox" />
            <label class="form-check-label" for="admin-changelog">Show changelog</label>
          </div>
          <div class="form-check mb-2">
            <input id="admin-api" v-model="settings.enable_api" class="form-check-input" type="checkbox" />
            <label class="form-check-label" for="admin-api">Enable external REST API (API keys &amp; Android)</label>
          </div>
          <p class="text-muted small">The web app always uses the JSON API with your session cookie. This toggle controls Bearer access for scripts and mobile clients.</p>
          <div class="form-check mb-2">
            <input id="admin-inbound" v-model="settings.enable_inbound_webhooks" class="form-check-input" type="checkbox" />
            <label class="form-check-label" for="admin-inbound">Enable inbound webhooks</label>
          </div>
          <p class="text-muted small">
            Allows project owners to expose a public receiver at <code>/api/v2/webhooks/inbound</code>
            (HMAC or shared secret, not API keys). Disabled until you turn this on.
          </p>
          <div class="form-check mb-2">
            <input id="admin-announcement" v-model="settings.enable_global_announcement" class="form-check-input" type="checkbox" />
            <label class="form-check-label" for="admin-announcement">Global announcement</label>
          </div>
          <div class="mb-3">
            <label class="form-label">Announcement text</label>
            <textarea v-model="settings.global_announcement_text" class="form-control" rows="2" maxlength="500" />
          </div>
          <p class="text-muted">Site Version: {{ settings.site_version || '—' }} <span class="small">(running binary)</span></p>
          <button type="submit" class="btn btn-primary" :disabled="busy">
            {{ busy ? 'Saving…' : 'Save settings' }}
          </button>
        </form>
      </div>
    </div>

    <div class="card mb-4">
      <div class="card-header"><h2 class="h5 mb-0">GitHub OAuth</h2></div>
      <div class="card-body">
        <p class="text-muted small">
          Optional. When configured, users can connect GitHub via OAuth in Settings.
          Create an OAuth App on GitHub with callback
          <code>/api/v2/auth/github/callback</code>
          (include your site base path if applicable). Users can always connect with a personal access token instead.
        </p>
        <form @submit.prevent="saveGitHubOAuthSettings">
          <div class="mb-3">
            <label class="form-label" for="github-oauth-client-id">Client ID</label>
            <input
              id="github-oauth-client-id"
              v-model="settings.github_oauth_client_id"
              type="text"
              class="form-control"
              autocomplete="off"
            />
          </div>
          <div class="mb-3">
            <label class="form-label" for="github-oauth-client-secret">Client secret</label>
            <input
              id="github-oauth-client-secret"
              v-model="githubOAuthSecretInput"
              type="password"
              class="form-control"
              autocomplete="new-password"
              :placeholder="
                settings.github_oauth_client_secret_set
                  ? '•••• configured (leave blank to keep)'
                  : 'Enter client secret'
              "
            />
          </div>
          <p class="small mb-3">
            Status:
            <span v-if="settings.github_oauth_configured" class="text-success">Configured</span>
            <span v-else class="text-muted">Not configured</span>
          </p>
          <button type="submit" class="btn btn-primary" :disabled="githubBusy">
            {{ githubBusy ? 'Saving…' : 'Save GitHub OAuth' }}
          </button>
        </form>
      </div>
    </div>

    <div class="card mb-4">
      <div class="card-header"><h2 class="h5 mb-0">Email</h2></div>
      <div class="card-body">
		<p class="text-muted small">
          System mail: password resets, site invites, project invites, and join-request alerts, plus notification
          email when you allow it below. Sends are rate-limited per recipient and site-wide, and notification
          email has its own limit so it never delays account mail.
          Extensions and project members cannot send through this mailer — use an email relay, ntfy, or a chat webhook instead.
        </p>
        <form @submit.prevent="saveEmailSettings">
          <div class="mb-3">
            <label class="form-label" for="email-provider">Provider</label>
            <select id="email-provider" v-model="settings.email_provider" class="form-select">
              <option value="">Disabled</option>
              <option value="mailgun">Mailgun</option>
              <option value="smtp">SMTP</option>
            </select>
          </div>

          <template v-if="settings.email_provider === 'mailgun' || settings.email_provider === 'smtp'">
            <div class="mb-3">
              <label class="form-label" for="email-from-name">From name</label>
              <input id="email-from-name" v-model="settings.email_from_name" type="text" class="form-control" placeholder="GoTodo" />
            </div>
            <div class="mb-3">
              <label class="form-label" for="email-from-address">From address</label>
              <input
                id="email-from-address"
                v-model="settings.email_from_address"
                type="email"
                class="form-control"
                placeholder="noreply@ordryn.com"
                required
              />
              <div class="form-text">
                Shown to recipients. May differ from the Mailgun or SMTP sending domain.
              </div>
            </div>
          </template>

          <template v-if="settings.email_provider === 'mailgun'">
            <div class="mb-3">
              <label class="form-label" for="email-mailgun-domain">Mailgun domain</label>
              <input
                id="email-mailgun-domain"
                v-model="settings.email_mailgun_domain"
                type="text"
                class="form-control"
                placeholder="mydomain.com"
                required
              />
              <div class="form-text">Sending domain used by Mailgun (signing/routing), not necessarily the From address.</div>
            </div>
            <div class="mb-3">
              <label class="form-label" for="email-mailgun-key">Mailgun API key</label>
              <input
                id="email-mailgun-key"
                v-model="mailgunApiKeyInput"
                type="password"
                class="form-control"
                autocomplete="new-password"
                :placeholder="settings.email_mailgun_api_key_set ? '•••• configured (leave blank to keep)' : 'Enter API key'"
              />
            </div>
          </template>

          <template v-if="settings.email_provider === 'smtp'">
            <div class="mb-3">
              <label class="form-label" for="email-smtp-host">SMTP host</label>
              <input id="email-smtp-host" v-model="settings.email_smtp_host" type="text" class="form-control" placeholder="smtp.example.com" required />
            </div>
            <div class="mb-3">
              <label class="form-label" for="email-smtp-port">SMTP port</label>
              <input id="email-smtp-port" v-model.number="settings.email_smtp_port" type="number" class="form-control" min="1" max="65535" required />
              <div class="form-text">Use 587 with STARTTLS, or 465 for implicit TLS.</div>
            </div>
            <div class="mb-3">
              <label class="form-label" for="email-smtp-username">SMTP username</label>
              <input id="email-smtp-username" v-model="settings.email_smtp_username" type="text" class="form-control" required />
            </div>
            <div class="mb-3">
              <label class="form-label" for="email-smtp-password">SMTP password</label>
              <input
                id="email-smtp-password"
                v-model="smtpPasswordInput"
                type="password"
                class="form-control"
                autocomplete="new-password"
                :placeholder="settings.email_smtp_password_set ? '•••• configured (leave blank to keep)' : 'Enter password'"
              />
            </div>
            <div class="form-check mb-3">
              <input id="email-smtp-tls" v-model="settings.email_smtp_tls" class="form-check-input" type="checkbox" />
              <label class="form-check-label" for="email-smtp-tls">Use STARTTLS (ignored for port 465, which always uses TLS)</label>
            </div>
          </template>

          <p v-if="!settings.email_provider" class="text-muted small">
            Outbound email is disabled. Password resets, invites, and join-request alerts will not send until a provider is configured.
          </p>

          <div class="form-check mb-3">
            <input
              id="email-notifications-enabled"
              v-model="settings.notification_emails_enabled"
              class="form-check-input"
              type="checkbox"
            />
            <label class="form-check-label" for="email-notifications-enabled">Allow notification email</label>
            <div class="form-text">
              Lets users choose to get notifications and due-date reminders by email, as they happen or as a daily
              summary. Everyone starts with email off; each user opts in from Profile → Notifications. Turning this on
              never sends older notifications. Links in these emails need <code>PUBLIC_URL</code> to be set.
            </div>
          </div>

          <div class="mb-3">
            <label class="form-label" for="email-audit-retention">Audit log retention (days)</label>
            <input
              id="email-audit-retention"
              v-model.number="settings.email_audit_retention_days"
              type="number"
              class="form-control"
              min="1"
              max="90"
              required
              style="max-width: 8rem"
            />
            <div class="form-text">
              Outbound email attempts are kept this many days, then deleted automatically.
              <RouterLink to="/admin/email-audit">View email log</RouterLink>
            </div>
          </div>

          <button type="submit" class="btn btn-primary" :disabled="emailBusy">
            {{ emailBusy ? 'Saving…' : 'Save email settings' }}
          </button>
        </form>
      </div>
    </div>

    <!-- Image hosting decides where the server sends requests and writes files, so only admins change it. -->
    <div v-if="isAdmin" class="card mb-4">
      <div class="card-header"><h2 class="h5 mb-0">Image hosting</h2></div>
      <div class="card-body">
        <p class="text-muted small">
          Optional. When configured, signed-in users can upload JPEG, PNG, GIF, or WebP images
          for task descriptions and comments. Use S3 for AWS, Cloudflare R2, DigitalOcean Spaces,
          or other S3-compatible APIs. Local uploads are stored on this server and served from
          <code>/uploads/</code>.
        </p>
        <form novalidate @submit.prevent="saveImageHostingSettings">
          <div class="mb-3">
            <label class="form-label" for="image-provider">Provider</label>
            <select id="image-provider" v-model="settings.image_hosting_provider" class="form-select">
              <option value="">Disabled</option>
              <option value="s3">S3-compatible (AWS, Cloudflare R2, DigitalOcean Spaces, MinIO)</option>
              <option value="local">Local uploads</option>
            </select>
          </div>
          <div class="mb-3">
            <label class="form-label" for="image-max-mb">Maximum image size (MB)</label>
            <input
              id="image-max-mb"
              v-model.number="imageMaxMB"
              type="number"
              class="form-control"
              min="1"
              max="50"
              required
              style="max-width: 8rem"
            />
            <div class="form-text">Applies to all providers. Allowed range is 1–50 MB.</div>
          </div>

          <template v-if="settings.image_hosting_provider === 's3'">
            <div class="mb-3">
              <label class="form-label" for="image-s3-endpoint">API endpoint</label>
              <input
                id="image-s3-endpoint"
                v-model="settings.image_s3_endpoint"
                type="text"
                inputmode="url"
                autocomplete="off"
                class="form-control"
                placeholder="https://nyc3.digitaloceanspaces.com"
                required
              />
              <div class="form-text">
                S3 API host only — do not include the bucket in the path. Examples:
                <code>https://s3.us-east-1.amazonaws.com</code>,
                <code>https://&lt;accountid&gt;.r2.cloudflarestorage.com</code>,
                <code>https://nyc3.digitaloceanspaces.com</code>.
                Cloudflare's dashboard copies
                <code>https://&lt;accountid&gt;.r2.cloudflarestorage.com/&lt;bucket&gt;</code>;
                drop the bucket segment.
              </div>
            </div>
            <div class="mb-3">
              <label class="form-label" for="image-s3-region">Region</label>
              <input
                id="image-s3-region"
                v-model="settings.image_s3_region"
                type="text"
                class="form-control"
                placeholder="auto"
                required
              />
              <div class="form-text">Use <code>auto</code> for Cloudflare R2.</div>
            </div>
            <div class="mb-3">
              <label class="form-label" for="image-s3-bucket">Bucket</label>
              <input
                id="image-s3-bucket"
                v-model="settings.image_s3_bucket"
                type="text"
                class="form-control"
                required
              />
            </div>
            <div class="mb-3">
              <label class="form-label" for="image-s3-access-key">Access key</label>
              <input
                id="image-s3-access-key"
                v-model="settings.image_s3_access_key"
                type="text"
                class="form-control"
                autocomplete="off"
                required
              />
            </div>
            <div class="mb-3">
              <label class="form-label" for="image-s3-secret">Secret key</label>
              <input
                id="image-s3-secret"
                v-model="s3SecretInput"
                type="password"
                class="form-control"
                autocomplete="new-password"
                :placeholder="
                  settings.image_s3_secret_key_set
                    ? '•••• configured (leave blank to keep)'
                    : 'Enter secret key'
                "
              />
            </div>
            <div class="mb-3">
              <label class="form-label" for="image-s3-public-url">Public URL</label>
              <input
                id="image-s3-public-url"
                v-model="settings.image_s3_public_url"
                type="text"
                inputmode="url"
                autocomplete="off"
                class="form-control"
                placeholder="https://cdn.example.com"
                required
              />
              <div class="form-text">
                Base URL used in markdown. For Spaces this is often the CDN endpoint; for R2, the public development URL or a custom domain.
              </div>
            </div>
            <div class="form-check mb-3">
              <input
                id="image-s3-path-style"
                v-model="settings.image_s3_force_path_style"
                class="form-check-input"
                type="checkbox"
              />
              <label class="form-check-label" for="image-s3-path-style">
                Use path-style URLs (recommended for R2, Spaces, and MinIO)
              </label>
            </div>
          </template>

          <template v-if="settings.image_hosting_provider === 'local'">
            <div class="mb-3">
              <label class="form-label" for="image-local-path">Upload directory</label>
              <input
                id="image-local-path"
                v-model="settings.image_local_path"
                type="text"
                class="form-control"
                placeholder="data/uploads"
              />
              <div class="form-text">
                <code>data/uploads</code> (the default) or a folder inside it. To store images elsewhere, mount or
                symlink <code>data/uploads</code>.
              </div>
            </div>
          </template>

          <p v-if="!settings.image_hosting_provider" class="text-muted small">
            Image uploads are disabled until a provider is selected.
          </p>

          <div
            v-if="imageTestResult"
            class="alert"
            :class="imageTestResult.ok ? 'alert-success' : 'alert-danger'"
            role="status"
          >
            {{ imageTestResult.message }}
          </div>

          <button type="submit" class="btn btn-primary" :disabled="imageBusy">
            {{ imageBusy ? 'Saving…' : 'Save image hosting' }}
          </button>
          <button
            type="button"
            class="btn btn-outline-secondary ms-2"
            :disabled="imageTestBusy || !settings.image_hosting_provider"
            @click="testImageHosting"
          >
            {{ imageTestBusy ? 'Testing…' : 'Test connection' }}
          </button>
          <div class="form-text mt-2">
            Test connection uploads a tiny image and deletes it. It uses the values on this form,
            including an unsaved secret key.
          </div>
        </form>
      </div>
    </div>
    <AdminBackupsCard v-if="isAdmin" />
  </div>
</template>
