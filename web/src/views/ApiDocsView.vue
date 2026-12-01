<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { pathPrefix } from '@/base'
import { useAuth } from '@/composables/useAuth'
import { useSite } from '@/composables/useSite'
import { siteSlug } from '@/utils/siteSlug'

const { isAuthenticated } = useAuth()
const { siteName, refresh: refreshSite } = useSite()
const basePath = ref(pathPrefix())
// Keys and MCP server names start with the site's own name.
const slug = computed(() => siteSlug(siteName.value))
const keyPrefix = computed(() => slug.value.replace(/-/g, ''))

onMounted(() => {
  document.body.classList.add('api-docs-page')
  void refreshSite()
})

onUnmounted(() => {
  document.body.classList.remove('api-docs-page')
})
</script>

<template>
<div class="container mt-3">
            <div class="card">
                <div class="card-body">
                    <h1 class="card-title">REST API v2</h1>
                    <p class="lead">
                        Machine-readable JSON API for managing your tasks, saved views, projects, and tags in {{ siteName }}.
                    </p>

                    <div v-if="!isAuthenticated" class="alert alert-info" role="alert">
                        <RouterLink to="/login">Log in</RouterLink>
                        and create an API key on your
                        <RouterLink :to="{ path: '/settings', hash: '#developer' }">settings</RouterLink>
                        page to start using the API.
                    </div>
                    <div v-else class="alert alert-info" role="alert">
                        Create and manage API keys on your
                        <RouterLink :to="{ path: '/settings', hash: '#developer' }">settings</RouterLink>
                        page.
                        Machine-readable OpenAPI spec:
                        <a :href="`${basePath}/openapi.yaml`"><code>/openapi.yaml</code></a>.
                    </div>

                    <nav class="api-docs-toc mb-4" aria-label="API documentation sections">
                        <ul class="list-inline mb-0">
                            <li class="list-inline-item"><a href="#overview">Overview</a></li>
                            <li class="list-inline-item"><a href="#authentication">Authentication</a></li>
                            <li class="list-inline-item"><a href="#project-keys">Project API keys</a></li>
                            <li class="list-inline-item"><a href="#local-agent-keys">Local agent keys</a></li>
                            <li class="list-inline-item"><a href="#ai-agents">AI agents &amp; MCP</a></li>
                            <li class="list-inline-item"><a href="#session-auth">Session auth (SPA)</a></li>
                            <li class="list-inline-item"><a href="#device-auth">Device authorization</a></li>
                            <li class="list-inline-item"><a href="#errors">Errors</a></li>
                            <li class="list-inline-item"><a href="#rate-limits">Rate limits</a></li>
                            <li class="list-inline-item"><a href="#tasks">Tasks</a></li>
                            <li class="list-inline-item"><a href="#saved-views">Saved views</a></li>
                            <li class="list-inline-item"><a href="#queries">Queries</a></li>
                            <li class="list-inline-item"><a href="#projects">Projects</a></li>
                            <li class="list-inline-item"><a href="#organizations">Organizations</a></li>
                            <li class="list-inline-item"><a href="#tags">Tags</a></li>
                            <li class="list-inline-item"><a href="#images">Images</a></li>
                        </ul>
                    </nav>

                    <h2 id="overview" class="h4 mt-4">Overview</h2>
                    <p>
                        All endpoints live under <code>{{ basePath }}/api/v2/</code> and return JSON.
                        Requests must include a valid API key (see <a href="#authentication">Authentication</a>).
                        Date and time fields use your account timezone for display; due dates are stored and returned as <code>YYYY-MM-DD</code>.
                        Paths under <code>/api/v1/</code> remain as a compatibility alias.
                    </p>
                    <table class="table table-sm api-docs-table">
                        <thead>
                            <tr>
                                <th>Method</th>
                                <th>Path</th>
                                <th>Description</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#overview"><code>/api/v2/health</code></a></td><td>Public health probe</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/auth/register</code></a></td><td>Register (session cookie)</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/auth/login</code></a></td><td>Login (session cookie; may require MFA)</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/auth/mfa/verify</code></a></td><td>Complete MFA login</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/auth/logout</code></a></td><td>Sign out this session</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/auth/verify-email</code></a></td><td>Confirm an email address</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/auth/resend-verification</code></a></td><td>Send a new confirmation link</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#session-auth"><code>/api/v2/auth/username-available</code></a></td><td>Check username availability</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#session-auth"><code>/api/v2/users/search</code></a></td><td>Search usernames for project invites or discussion mentions</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-warning text-dark">PATCH</span></td><td><a href="#session-auth"><code>/api/v2/me</code></a></td><td>Current user / update profile prefs</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/me/username</code></a></td><td>One-time username claim</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/me/password</code></a></td><td>Change password</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/me/sign-out-others</code></a></td><td>Sign out other devices</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#session-auth"><code>/api/v2/me/mfa</code></a></td><td>MFA status</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/me/mfa/setup</code></a></td><td>Start MFA enrollment</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/me/mfa/enable</code></a></td><td>Confirm TOTP and enable MFA</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/me/mfa/disable</code></a></td><td>Disable MFA</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/me/mfa/recovery-codes</code></a></td><td>Replace recovery codes</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><a href="#session-auth"><code>/api/v2/api-keys</code></a></td><td>List / create API keys</td></tr>
                            <tr><td><span class="badge bg-warning text-dark">PATCH</span> <span class="badge bg-danger">DELETE</span></td><td><a href="#session-auth"><code>/api/v2/api-keys/{id}</code></a></td><td>Rename or revoke an API key</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><a href="#project-keys"><code>/api/v2/projects/{id}/api-keys</code></a></td><td>List / create project-scoped API keys</td></tr>
                            <tr><td><span class="badge bg-danger">DELETE</span></td><td><a href="#project-keys"><code>/api/v2/projects/{id}/api-keys/{keyId}</code></a></td><td>Revoke a project API key</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><a href="#ai-agents"><code>/api/v2/projects/{id}/agents</code></a></td><td>List / add AI agents (managers)</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-warning text-dark">PATCH</span> <span class="badge bg-danger">DELETE</span></td><td><a href="#ai-agents"><code>/api/v2/projects/{id}/agents/{agentId}</code></a></td><td>Get, configure, or remove an agent</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><a href="#ai-agents"><code>/api/v2/projects/{id}/agents/{agentId}/keys</code></a></td><td>List / mint keys that act as the agent</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#ai-agents"><code>/api/v2/projects/{id}/agents/{agentId}/webhook-secret</code></a></td><td>Rotate the webhook signing secret</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#ai-agents"><code>/api/v2/projects/{id}/agents/runs</code></a></td><td>Agent run history</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><a href="#ai-agents"><code>/api/v2/tasks/{id}/agent-runs</code></a></td><td>Runs on a task / send a task to an agent</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#ai-agents"><code>/api/v2/agent</code></a>, <code>/api/v2/agent/runs</code></td><td>Agent keys: who am I, my queue</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#ai-agents"><code>/api/v2/agent/runs/{runId}/start|finish</code></a></td><td>Agent keys: start or finish a run</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#ai-agents"><code>/api/v2/mcp</code></a></td><td>Agent keys: Model Context Protocol endpoint</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><a href="#automation"><code>/api/v2/projects/{id}/automations</code></a></td><td>List / create automation rules (managers)</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-warning text-dark">PATCH</span> <span class="badge bg-danger">DELETE</span></td><td><a href="#automation"><code>/api/v2/projects/{id}/automations/{ruleId}</code></a></td><td>Get, edit, or delete a rule</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#automation"><code>/api/v2/projects/{id}/automations/preview|reorder</code></a></td><td>Dry-run a rule / set rule order</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#automation"><code>/api/v2/projects/{id}/automations/runs</code></a></td><td>Rule run history</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#tasks"><code>/api/v2/tasks</code></a></td><td>List tasks (with filters and pagination)</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#tasks"><code>/api/v2/tasks</code></a></td><td>Create a task</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#tasks"><code>/api/v2/tasks/{id}</code></a></td><td>Get one task</td></tr>
                            <tr><td><span class="badge bg-warning text-dark">PATCH</span></td><td><a href="#tasks"><code>/api/v2/tasks/{id}</code></a></td><td>Update a task</td></tr>
                            <tr><td><span class="badge bg-danger">DELETE</span></td><td><a href="#tasks"><code>/api/v2/tasks/{id}</code></a></td><td>Move a task to the trash (returns undo_token)</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#tasks"><code>/api/v2/tasks/{id}/archive</code></a></td><td>Archive a task (applies protected archived tag)</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#tasks"><code>/api/v2/tasks/{id}/restore</code></a></td><td>Restore an archived task</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#tasks"><code>/api/v2/tasks/reorder</code></a></td><td>Reorder tasks</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#tasks"><code>/api/v2/tasks/bulk</code></a></td><td>Bulk actions</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#tasks"><code>/api/v2/tasks/undo</code></a></td><td>Restore deleted tasks via undo_token</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#tasks"><code>/api/v2/trash</code></a></td><td>List the trash</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#tasks"><code>/api/v2/trash/{id}/restore</code></a></td><td>Restore a trashed task</td></tr>
                            <tr><td><span class="badge bg-danger">DELETE</span></td><td><a href="#tasks"><code>/api/v2/trash/{id}</code></a></td><td>Permanently delete a trashed task</td></tr>
                            <tr><td><span class="badge bg-danger">DELETE</span></td><td><a href="#tasks"><code>/api/v2/trash</code></a></td><td>Empty the trash</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#tasks"><code>/api/v2/tasks/{id}/events</code></a></td><td>Task activity timeline</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#saved-views"><code>/api/v2/saved-views</code></a></td><td>List saved views</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#saved-views"><code>/api/v2/saved-views</code></a></td><td>Create a saved view</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#saved-views"><code>/api/v2/saved-views/{id}</code></a></td><td>Get one saved view</td></tr>
                            <tr><td><span class="badge bg-info text-dark">PUT</span> <span class="badge bg-warning text-dark">PATCH</span></td><td><a href="#saved-views"><code>/api/v2/saved-views/{id}</code></a></td><td>Replace or update a saved view</td></tr>
                            <tr><td><span class="badge bg-danger">DELETE</span></td><td><a href="#saved-views"><code>/api/v2/saved-views/{id}</code></a></td><td>Delete a saved view</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#queries"><code>/api/v2/saved-views/{id}/results</code></a></td><td>Run a saved query (one page)</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#queries"><code>/api/v2/saved-views/{id}/export</code></a></td><td>Saved query results as CSV</td></tr>
                            <tr><td><span class="badge bg-info text-dark">PUT</span> <span class="badge bg-danger">DELETE</span></td><td><a href="#queries"><code>/api/v2/saved-views/{id}/dashboard</code></a></td><td>Pin or unpin a query on your dashboard</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#queries"><code>/api/v2/queries/run</code></a></td><td>Run a query definition without saving it</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#queries"><code>/api/v2/queries/export</code></a></td><td>Unsaved query results as CSV</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#queries"><code>/api/v2/queries/options</code></a></td><td>Fields, operators, and picker values for the query editor</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><code>/api/v2/task-templates</code></td><td>List your templates (plus a project's with <code>?project_id=</code>) or create one</td></tr>
                            <tr><td><span class="badge bg-info text-dark">PUT</span> <span class="badge bg-danger">DELETE</span></td><td><code>/api/v2/task-templates/{id}</code></td><td>Replace or delete a template</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/task-templates/{id}/apply</code></td><td>Create a task and its subtasks from a template</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><code>/api/v2/tasks/{id}/attachments</code></td><td>List or upload (multipart <code>file</code>) task files, when the admin allows attachments</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-danger">DELETE</span></td><td><code>/api/v2/tasks/{id}/attachments/{attachmentId}</code></td><td>Download (<code>?download=1</code> forces a download) or remove a file</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#projects"><code>/api/v2/project-roles</code></a></td><td>Site project-role catalog</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><a href="#organizations"><code>/api/v2/organizations</code></a></td><td>List / create organizations</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><a href="#organizations"><code>/api/v2/organization-invites</code></a></td><td>Pending organization invites / accept</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#projects"><code>/api/v2/projects/{id}/roles</code></a></td><td>Assignable roles for a project</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span> <span class="badge bg-warning text-dark">PATCH</span> <span class="badge bg-danger">DELETE</span></td><td><a href="#projects"><code>/api/v2/projects/{id}/roles</code></a></td><td>Project custom roles</td></tr>
                            <tr><td><span class="badge bg-info text-dark">PUT</span></td><td><a href="#projects"><code>/api/v2/projects/{id}/statuses/{statusId}/gates</code></a></td><td>Status enter/leave role gates</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#projects"><code>/api/v2/projects</code></a></td><td>Create a project</td></tr>
                            <tr><td><span class="badge bg-warning text-dark">PATCH</span></td><td><a href="#projects"><code>/api/v2/projects/{id}</code></a></td><td>Rename a project</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#projects"><code>/api/v2/projects/{id}/insights</code></a></td><td>Team dashboard: counts, weekly throughput, per-person workload (needs <code>insights:people</code>), sprint burndown (<code>?sprint_id=</code>)</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#projects"><code>/api/v2/projects/{id}/status-counts</code></a></td><td>Task count per board column for a sprint (<code>?sprint_id=</code>, default backlog), ignoring list filters</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#projects"><code>/api/v2/projects/{id}/archive</code></a></td><td>Archive a project (owner only)</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#projects"><code>/api/v2/projects/{id}/restore</code></a></td><td>Restore an archived project (owner only)</td></tr>
                            <tr><td><span class="badge bg-danger">DELETE</span></td><td><a href="#projects"><code>/api/v2/projects/{id}</code></a></td><td>Delete a project</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><a href="#tags"><code>/api/v2/tags</code></a></td><td>List tags</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#tags"><code>/api/v2/tags</code></a></td><td>Create a tag</td></tr>
                            <tr><td><span class="badge bg-warning text-dark">PATCH</span></td><td><a href="#tags"><code>/api/v2/tags/{id}</code></a></td><td>Update a tag (name and/or color)</td></tr>
                            <tr><td><span class="badge bg-danger">DELETE</span></td><td><a href="#tags"><code>/api/v2/tags/{id}</code></a></td><td>Delete a tag</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><a href="#images"><code>/api/v2/images</code></a></td><td>Upload an image (S3 or local hosting)</td></tr>
                        </tbody>
                    </table>

                    <h2 id="authentication" class="h4 mt-4">Authentication</h2>
                    <p>
                        Send your API key in the <code>Authorization</code> header using the Bearer scheme:
                    </p>
                    <pre class="api-docs-pre"><code>Authorization: Bearer YOUR_API_KEY</code></pre>
                    <p class="text-muted small mb-0">
                        Personal keys are created on the profile page; project keys in a project's settings under
                        <strong>API keys</strong>. Either is shown in full only once at creation.
                        Revoked keys stop working immediately. The API requires the server's state store (Redis or Postgres) for key validation and rate limiting.
                    </p>

                    <h2 id="project-keys" class="h4 mt-4">Project API keys</h2>
                    <p>
                        Project managers can mint keys that only work inside one project. A project key acts as the
                        manager who created it, so their project role still applies, but it is further limited to the
                        scopes chosen at creation:
                    </p>
                    <table class="table table-sm">
                        <thead><tr><th>Scope</th><th>Allows</th></tr></thead>
                        <tbody>
                            <tr><td><code>tasks:read</code></td><td><code>GET /tasks</code>, <code>GET /tasks/{id}</code>, <code>GET /tasks/{id}/comments</code>, and <code>GET</code> on the project, its <code>statuses</code>, <code>sprints</code> and <code>custom-fields</code></td></tr>
                            <tr><td><code>tasks:write</code></td><td><code>POST /tasks</code> (with this <code>project_id</code>) and <code>PATCH /tasks/{id}</code></td></tr>
                            <tr><td><code>comments:write</code></td><td><code>POST /tasks/{id}/comments</code></td></tr>
                        </tbody>
                    </table>
                    <p class="text-muted small">
                        Every other endpoint returns <code>403</code>, including deleting tasks and managing keys. Tasks in
                        other projects return <code>404</code>, <code>GET /tasks</code> is always filtered to the key's
                        project, and tasks cannot be moved out of it. Keys can expire, and stop working if their creator
                        loses manage access to the project.
                    </p>
                    <pre class="api-docs-pre"><code>POST {{ basePath }}/api/v2/projects/12/api-keys
Content-Type: application/json

{ "name": "Zapier intake", "scopes": ["tasks:read", "tasks:write"], "expires_at": "2027-01-01T00:00:00Z" }

→ 201 { "id", "name", "key_prefix", "scopes", "expires_at", "key": "{{ keyPrefix }}_…" }</code></pre>

                    <h2 id="local-agent-keys" class="h4 mt-4">Local agent keys</h2>
                    <p>
                        A local agent key lets an AI agent on your own machine (Claude Code, Codex, Gemini CLI, Cursor, or a
                        script) read your tasks while you work with it in your editor, for example “check out task #123”.
                        Create one under profile → Developer → <strong>Local AI agents</strong>, or with
                        <code>POST /api/v2/api-keys</code> and <code>"kind": "local_agent"</code>. It acts as you, so the agent
                        sees what you see and anything it posts appears under your name. It only reaches tasks: <code>/mcp</code>,
                        <code>GET /me</code>, task list/get/create/update/claim, task comments, project details, statuses, sprints,
                        custom fields, and tags. Key management, account settings, deletes, and everything else return 403.
                    </p>
                    <p>
                        Scopes match project keys and <code>tasks:read</code> is required. Add <code>tasks:write</code> or
                        <code>comments:write</code> only if the agent should update tasks or comment. Set <code>project_id</code>
                        to limit the key to one project: other projects' tasks then return 404 and lists are filtered to it.
                    </p>
                    <p>
                        A project can keep local agents out with its <code>local_agents_enabled</code> setting, or by leaving
                        <code>local_agents:use</code> off a role. Projects show <code>local_agents_allowed</code> for you. A key
                        limited to such a project gets 403 <code>agents_disabled</code>; a key for all your projects gets 404 for
                        its tasks and lists leave it out.
                    </p>
                    <p>
                        What the agent does is marked: comments carry <code>posted_via: "local_agent"</code>, task history
                        events and notifications carry <code>actor_via: "local_agent"</code>, and the app shows them as
                        <strong>via AI agent</strong> under your name.
                    </p>
                    <pre class="api-docs-pre"><code>POST {{ basePath }}/api/v2/api-keys
Content-Type: application/json

{ "name": "Laptop – Claude Code", "kind": "local_agent", "scopes": ["tasks:read", "comments:write"], "project_id": 12, "expires_at": null }

→ 201 { "id", "name", "kind": "local_agent", "scopes", "project_id", "project_name", "expires_at", "key": "{{ keyPrefix }}_…" }</code></pre>
                    <p>
                        Over MCP, a local agent key gets <code>get_context</code>, <code>get_project</code>, <code>get_task</code>
                        (with <code>include_comments</code>), <code>get_task_comments</code>, and <code>list_tasks</code>
                        (<code>mine: true</code> for tasks you've claimed). With <code>tasks:write</code> it also gets
                        <code>update_task</code>, <code>move_task</code>, <code>create_task</code>, and <code>claim_task</code>,
                        and with <code>comments:write</code> it gets <code>add_comment</code>. Tools outside the key's scopes
                        aren't listed. <code>task_id</code> also accepts <code>"#123"</code> or a pasted <code>/tasks/123</code> link.
                    </p>
                    <pre class="api-docs-pre"><code>claude mcp add --transport http {{ slug }} https://todo.example.com{{ basePath }}/api/v2/mcp \
  --header "Authorization: Bearer {{ keyPrefix }}_…"</code></pre>

                    <h2 id="ai-agents" class="h4 mt-4">AI agents &amp; MCP</h2>
                    <p>
                        Project managers can add AI agents under project settings → <strong>AI agents</strong> (or
                        <code>POST /api/v2/projects/{id}/agents</code>). An agent is a real project member backed by a bot
                        account with its own <code>@handle</code> and role, so its comments, claims, and edits are attributed
                        to it. Agents cannot sign in, get no notifications, and never trigger other agents.
                    </p>
                    <p>
                        A <strong>run</strong> asks an agent to work on one task. Runs start when a permitted member
                        <code>@mentions</code> the agent in a comment, moves a card into one of its trigger columns, or calls
                        <code>POST /api/v2/tasks/{id}/agent-runs</code> with <code>{ "agent_id", "note" }</code>. An agent has at
                        most one open run per task and an hourly run limit. Run status goes
                        <code>queued → running → succeeded | failed</code>, or <code>cancelled</code>.
                    </p>
                    <p>
                        Who counts as permitted is set by <code>trigger_by</code>: <code>managers</code> (default),
                        <code>writers</code> (anyone who can edit tasks), or <code>selected</code>. With <code>selected</code>, only callers
                        whose project role is in <code>trigger_role_slugs</code> or whose user id is in <code>trigger_user_ids</code>
                        qualify, and managers are not implied. Mentions and column moves from anyone else are ignored
                        silently. <code>POST …/agent-runs</code> from them returns <code>403</code>.
                    </p>
                    <h3 class="h6 mt-3">Agent keys and guardrails</h3>
                    <p>
                        <code>POST /api/v2/projects/{id}/agents/{agentId}/keys</code> mints a key that acts as the agent. It
                        gets the project-key allowlist above plus <code>POST|DELETE /tasks/{id}/claim</code>,
                        <code>/agent/*</code>, and <code>/mcp</code>. Every write is checked against the agent's guardrails:
                    </p>
                    <ul class="small">
                        <li><code>editable_fields</code>: which <code>PATCH /tasks/{id}</code> keys it may send (<code>status</code>,
                            <code>title</code>, <code>description</code>, <code>priority</code>, <code>due_date</code>, <code>tags</code>,
                            <code>estimate</code>, <code>sprint</code>, <code>custom_fields</code>). Unknown keys are refused.</li>
                        <li><code>allowed_status_ids</code>: columns it may move cards into (empty = any non-done column).</li>
                        <li><code>can_complete</code>: needed for <code>completed</code> and for moving into a done column.</li>
                        <li><code>can_create_tasks</code>: needed for <code>POST /tasks</code> and re-parenting.</li>
                        <li><code>can_comment</code>: needed for <code>POST /tasks/{id}/comments</code>.</li>
                    </ul>
                    <p class="text-muted small">
                        The agent's project role and the board's status gates still apply. Refusals return
                        <code>403</code> with code <code>agent_guardrail</code>. A paused agent's keys return
                        <code>403 agent_paused</code>, and a removed agent's keys return <code>401</code>.
                    </p>
                    <h3 class="h6 mt-3">Working the queue over REST</h3>
                    <pre class="api-docs-pre"><code>GET  {{ basePath }}/api/v2/agent                      → name, instructions, guardrails, board statuses
GET  {{ basePath }}/api/v2/agent/runs                 → open runs (?status=queued,running,succeeded,…)
POST {{ basePath }}/api/v2/agent/runs/41/start
GET  {{ basePath }}/api/v2/tasks/88                   → the task;  GET /tasks/88/comments → discussion
POST {{ basePath }}/api/v2/tasks/88/comments           { "body": "Fixed in #412; tests pass." }
PATCH {{ basePath }}/api/v2/tasks/88                   { "status_id": 7 }
POST {{ basePath }}/api/v2/agent/runs/41/finish        { "status": "succeeded", "summary": "Fixed and moved to Review" }</code></pre>
                    <p class="small text-muted">Finishing or cancelling a run releases the agent's claim on the card.</p>
                    <h3 class="h6 mt-3">Webhook delivery</h3>
                    <p>
                        If the agent has a <code>webhook_url</code> (public HTTPS), each new run is POSTed to it with
                        <code>X-Ordryn-Event: agent.run</code>, <code>X-Ordryn-Event-Id</code>, and, once a secret is set,
                        <code>X-Ordryn-Signature: sha256=&lt;hex HMAC-SHA256 of the raw body&gt;</code>. Delivery is tried once.
                        A failed delivery is shown on the run, and the run stays in the agent's queue. The body never contains
                        a key:
                    </p>
                    <pre class="api-docs-pre"><code>{
  "event": "agent.run",
  "run": { "id": 41, "trigger": "mention", "note": "@release_bot please fix…", "triggered_by": { "id": 3, "username": "ada" } },
  "agent": { "id": 2, "name": "Release Bot", "handle": "release_bot", "instructions": "…" },
  "project": { "id": 12, "name": "Website" },
  "task": { "id": 88, "title": "…", "description": "…", "status": "AI queue", "status_id": 6, "priority": 2, "due_date": "", "tags": [], "fields": {}, "url": "https://…/tasks/88" },
  "guardrails": { "editable_fields": ["status"], "allowed_status_ids": [7], "can_complete": false, "can_create_tasks": false, "can_comment": true, "role": "editor" },
  "api": { "base_url": "https://…/api/v2", "mcp_url": "https://…/api/v2/mcp" }
}</code></pre>
                    <h3 class="h6 mt-3">MCP (Claude Code and other MCP clients)</h3>
                    <p>
                        <code>POST /api/v2/mcp</code> is a Model Context Protocol server (streamable HTTP, JSON responses)
                        for agent keys and <a href="#local-agent-keys">local agent keys</a>. Agent keys get: <code>get_agent_context</code>, <code>list_my_runs</code>, <code>start_run</code>,
                        <code>finish_run</code>, <code>get_task</code>, <code>get_task_comments</code>, <code>list_tasks</code>,
                        <code>add_comment</code>, <code>move_task</code>, <code>update_task</code>, <code>create_task</code>. Each
                        tool runs through the REST API with the same key, so guardrails and rate limits are identical.
                        Refusals come back as tool results with <code>isError: true</code>.
                    </p>
                    <pre class="api-docs-pre"><code>claude mcp add --transport http {{ slug }}-release_bot https://todo.example.com{{ basePath }}/api/v2/mcp \
  --header "Authorization: Bearer {{ keyPrefix }}_…"</code></pre>

                    <h2 id="automation" class="h4 mt-4">Automation rules</h2>
                    <p>
                        Project managers manage rules at <code>/api/v2/projects/{id}/automations</code> (project settings →
                        <strong>Rules</strong> in the app). A rule is <code>{ name, enabled, trigger_type, trigger_config,
                        conditions, actions }</code>: up to 25 per project and 5 actions per rule. Event triggers are
                        <code>task.*</code> names (plus <code>task.unblocked</code>). Timed triggers (<code>time.overdue</code>,
                        <code>time.due_soon</code>, <code>time.completed_ago</code>, <code>time.in_status</code>,
                        <code>time.inactive</code>, <code>time.sprint_ended</code>) take <code>trigger_config.days</code>, are
                        checked every 15 minutes, and act once per task per episode.
                    </p>
                    <p>
                        Actions run as the protected site account <code>@automation</code>, which holds a built-in role on every
                        project (edit, status, sprint, claim, complete, archive; never delete or manage). Its changes show as
                        <em>Automation</em> in history and never trigger other rules. Each change is logged at
                        <code>GET …/automations/runs</code>. <code>POST …/automations/preview</code> takes the same body and
                        returns the tasks the rule would match, without changing anything. Rules pause themselves after 10
                        failed runs in a row or 200 runs in an hour (<code>paused_reason</code>), and turning a rule back on clears
                        the streak. Project-scoped API keys can't reach these endpoints.
                    </p>

                    <h2 id="session-auth" class="h4 mt-4">Session auth (SPA)</h2>
                    <p>
                        Browser / SPA clients can register and log in with JSON and receive an httpOnly session cookie
                        (same cookie store as the legacy web UI). Resource routes under <code>/api/v2</code> accept either
                        that cookie or a Bearer API key.
                        Session traffic uses a higher rate-limit budget than Bearer keys; see <a href="#rate-limits">Rate limits</a>.
                    </p>
                    <table class="table table-sm api-docs-table">
                        <thead>
                            <tr>
                                <th>Method</th>
                                <th>Path</th>
                                <th>Auth</th>
                                <th>Description</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/auth/register</code></td><td>Public (API enabled)</td><td>Create account with unique <code>user_name</code>; respects invite-only settings; sets session cookie; returns user JSON</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/auth/login</code></td><td>Public (API enabled)</td><td>Email/password login; if MFA is enabled returns <code>{"mfa_required":true}</code> with a pending cookie instead of a full session</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/auth/mfa/verify</code></td><td>Public (pending MFA cookie)</td><td>Submit a TOTP or recovery code to complete login</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/auth/logout</code></td><td>API enabled</td><td>Signs out this session (cookie cleared and revoked)</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><code>/api/v2/auth/username-available</code></td><td>Public</td><td>Check username format and availability</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><code>/api/v2/users/search</code></td><td>Session cookie or Bearer</td><td>Username prefix search for project invites, or project members when <code>project_id</code> is set (no emails)</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-warning text-dark">PATCH</span></td><td><code>/api/v2/me</code></td><td>Session cookie or Bearer</td><td>Read profile or update prefs (username not editable here)</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/me/username</code></td><td>Session cookie or Bearer</td><td>One-time username claim when <code>username_change_available</code></td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/me/password</code></td><td>Session cookie or Bearer</td><td>Change password; signs out other sessions</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/me/sign-out-others</code></td><td>Session cookie or Bearer</td><td>Sign out every other session</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><code>/api/v2/me/mfa</code></td><td>Session cookie or Bearer</td><td>Whether MFA is enabled and unused recovery codes remaining</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/me/mfa/setup</code></td><td>Session cookie or Bearer</td><td>Begin TOTP enrollment; returns secret and otpauth URL</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/me/mfa/enable</code></td><td>Session cookie or Bearer</td><td>Confirm a TOTP code; returns five recovery codes once</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/me/mfa/disable</code></td><td>Session cookie or Bearer</td><td>Turn MFA off with a TOTP or recovery code</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/me/mfa/recovery-codes</code></td><td>Session cookie or Bearer</td><td>Replace recovery codes after proving TOTP or a remaining code</td></tr>
                            <tr><td><span class="badge bg-success">GET</span> <span class="badge bg-primary">POST</span></td><td><code>/api/v2/api-keys</code></td><td>Session cookie or Bearer</td><td>List or create keys</td></tr>
                            <tr><td><span class="badge bg-warning text-dark">PATCH</span> <span class="badge bg-danger">DELETE</span></td><td><code>/api/v2/api-keys/{id}</code></td><td>Session cookie or Bearer</td><td>Rename (label only) or revoke a key</td></tr>
                        </tbody>
                    </table>
                    <pre class="api-docs-pre"><code>POST {{ basePath }}/api/v2/auth/login
Content-Type: application/json

{ "email": "you@example.com", "password": "secret" }

→ 200 { "id", "email", "user_name", "timezone", "items_per_page", "permissions", "username_change_available", "mfa_enabled" }
   (+ Set-Cookie: session=…)
→ 200 { "mfa_required": true } when MFA is enabled (pending cookie only)

POST {{ basePath }}/api/v2/auth/mfa/verify
{ "code": "123456" }
→ 200 user JSON (+ full session cookie)</code></pre>
                    <p class="text-muted small">
                        Password reset is also available via <code>/api/v2/auth/forgot-password</code> and <code>/api/v2/auth/reset-password</code>.
                        Resetting a password does not disable MFA. Bearer API keys skip the MFA login step.
                    </p>

                    <h2 id="device-auth" class="h4 mt-4">Device authorization</h2>
                    <p>
                        Mobile and desktop clients can obtain an API key through a browser hand-off when you are already signed in on the web.
                        The client requests a device code, opens the verification URL in a browser, and polls until you approve access.
                    </p>
                    <table class="table table-sm api-docs-table">
                        <thead>
                            <tr>
                                <th>Method</th>
                                <th>Path</th>
                                <th>Auth</th>
                                <th>Description</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/auth/device/code</code></td><td>Public (API enabled)</td><td>Start device authorization; returns <code>device_code</code>, <code>user_code</code>, and verification URLs</td></tr>
                            <tr><td><span class="badge bg-primary">POST</span></td><td><code>/api/v2/auth/device/token</code></td><td>Public (API enabled)</td><td>Poll for approval; returns <code>api_key</code> once when approved</td></tr>
                            <tr><td><span class="badge bg-success">GET</span></td><td><code>/auth/device?user_code=…</code></td><td>Browser session (optional)</td><td>Approve or deny the request in the browser; returns to the app via <code>redirect_uri</code> when set</td></tr>
                        </tbody>
                    </table>
                    <h3 class="h5 mt-3">Start authorization</h3>
                    <pre class="api-docs-pre"><code>POST {{ basePath }}/api/v2/auth/device/code
Content-Type: application/json

{
  "client_name": "Android app",
  "redirect_uri": "ordryn://auth-complete"
}</code></pre>
                    <p class="text-muted small">
                        Response includes <code>verification_uri_complete</code> (open in a browser), <code>expires_in</code> (600 seconds), and <code>interval</code> (poll every 5 seconds).
                        Optional <code>redirect_uri</code> must be <code>ordryn://auth-complete</code>; after approve/deny the browser opens
                        <code>ordryn://auth-complete?status=approved</code> or <code>ordryn://auth-complete?error=access_denied</code>.
                    </p>
                    <h3 class="h5 mt-3">Poll for token</h3>
                    <pre class="api-docs-pre"><code>POST {{ basePath }}/api/v2/auth/device/token
Content-Type: application/json

{
  "device_code": "DEVICE_CODE",
  "grant_type": "urn:ietf:params:oauth:grant-type:device_code"
}</code></pre>
                    <p class="text-muted small mb-0">
                        While pending, the token endpoint returns <code>400</code> with <code>{"error":"authorization_pending"}</code>.
                        On approval it returns <code>api_key</code>, <code>name</code>, and <code>key_prefix</code> once.
                        Approving again with the same <code>client_name</code> rotates (revokes) the previous key for that name.
                    </p>

                    <h2 id="errors" class="h4 mt-4">Errors</h2>
                    <p>Failed requests return JSON with a stable <code>error</code> code and a human-readable <code>message</code>:</p>
                    <pre class="api-docs-pre"><code>{
  "error": "unauthorized",
  "message": "Invalid or revoked API key."
}</code></pre>
                    <table class="table table-sm api-docs-table">
                        <thead>
                            <tr>
                                <th>HTTP</th>
                                <th><code>error</code></th>
                                <th>When</th>
                            </tr>
                        </thead>
                        <tbody>
                            <tr><td>400</td><td><code>invalid_request</code></td><td>Bad parameters or JSON body</td></tr>
                            <tr><td>400</td><td><code>authorization_pending</code> / <code>access_denied</code> / <code>expired_token</code></td><td>Device authorization polling states</td></tr>
                            <tr><td>401</td><td><code>unauthorized</code></td><td>Missing, invalid, or revoked API key</td></tr>
                            <tr><td>403</td><td><code>api_disabled</code></td><td>REST API disabled in site settings</td></tr>
                            <tr><td>404</td><td><code>not_found</code></td><td>Resource not found (or not owned by you)</td></tr>
                            <tr><td>405</td><td><code>method_not_allowed</code></td><td>HTTP method not supported for this path</td></tr>
                            <tr><td>409</td><td><code>name_conflict</code> / <code>limit_reached</code></td><td>Saved view name or per-user limit conflict</td></tr>
                            <tr><td>429</td><td><code>rate_limit_exceeded</code></td><td>Too many requests (see <code>Retry-After</code> header)</td></tr>
                            <tr><td>503</td><td><code>api_unavailable</code></td><td>State store (Redis or Postgres) unavailable</td></tr>
                            <tr><td>500</td><td><code>internal_error</code></td><td>Unexpected server error</td></tr>
                        </tbody>
                    </table>

                    <h2 id="rate-limits" class="h4 mt-4">Rate limits</h2>
                    <p>
                        Limits apply per user using independent token buckets in the state store
                        (reads and writes do not share a budget):
                    </p>
                    <p class="fw-semibold mb-1">External API (Bearer API key)</p>
                    <ul>
                        <li><strong>Read</strong> requests (<code>GET</code>): 120 requests per minute (refill ~2/sec)</li>
                        <li><strong>Write</strong> requests (<code>POST</code>, <code>PUT</code>, <code>PATCH</code>, <code>DELETE</code>): 60 requests per minute (refill ~1/sec)</li>
                    </ul>
                    <p class="fw-semibold mb-1">Web app (session cookie)</p>
                    <ul>
                        <li><strong>Read</strong> requests (<code>GET</code>): 600 requests per minute (refill ~10/sec)</li>
                        <li><strong>Write</strong> requests: 240 requests per minute (refill ~4/sec)</li>
                    </ul>
                    <p class="text-muted small mb-0">
                        When limited, the response is <code>429</code> with a <code>Retry-After</code> header (seconds until you can retry).
                        Session limits are higher so the UI can move cards and edit boards without competing with machine API clients.
                    </p>

                    <h2 id="tasks" class="h4 mt-4">Tasks</h2>

                    <h3 class="h5 mt-3">Task object</h3>
                    <pre class="api-docs-pre"><code>{
  "id": 42,
  "title": "Buy groceries",
  "description": "Milk, eggs, bread",
  "completed": false,
  "due_date": "2026-07-15",
  "project_id": 3,
  "project": "Personal",
  "priority": 2,
  "position": 5,
  "tags": [
  { "id": 1, "name": "errands", "color": "#6c757d", "project_id": 3 }
  ],
  "created_at": "2026-07-01T14:30:00Z",
  "modified_at": "2026-07-10T09:00:00Z"
}</code></pre>
                    <p class="text-muted small">
                        <code>priority</code>: 0 = None, 1 = Low, 2 = Medium, 3 = High.
                        <code>due_date</code> is empty string when unset.
                        <code>project_id</code> is omitted when the task has no project.
                    </p>

                    <h3 class="h5 mt-3">List tasks</h3>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/tasks</code></p>
                    <p>Query parameters (all optional):</p>
                    <table class="table table-sm api-docs-table">
                        <thead>
                            <tr><th>Parameter</th><th>Values</th><th>Description</th></tr>
                        </thead>
                        <tbody>
                            <tr><td><code>project</code></td><td>project ID, <code>none</code>, or <code>0</code></td><td>Filter by project</td></tr>
                            <tr><td><code>status</code></td><td><code>incomplete</code>, <code>complete</code></td><td>Completion status</td></tr>
                            <tr><td><code>due</code></td><td><code>overdue</code>, <code>today</code>, <code>week</code>, <code>through_week</code>, <code>none</code></td><td>Due date quick filter</td></tr>
                            <tr><td><code>completed</code></td><td><code>week</code></td><td>Tasks completed in the last 7 days</td></tr>
                            <tr><td><code>priority</code></td><td><code>0</code>–<code>3</code>, or a list like <code>2,3</code></td><td>Priority level; a list matches any of them</td></tr>
                            <tr><td><code>tag</code></td><td>tag ID or name, or up to 10 comma-separated</td><td>Filter by tag (name matches across accessible namespaces when not in a project view); a list matches tasks with any of them</td></tr>
                            <tr><td><code>sort</code></td><td><code>priority</code></td><td>Sort by priority (descending)</td></tr>
                            <tr><td><code>search</code></td><td>text</td><td>Search title, description, and tag names; <code>42</code> or <code>#42</code> also finds task 42</td></tr>
                            <tr><td><code>page</code></td><td>integer ≥ 1</td><td>Page number (default 1)</td></tr>
                            <tr><td><code>per_page</code></td><td>1–100</td><td>Results per page (default 50)</td></tr>
                        </tbody>
                    </table>
                    <p>Response:</p>
                    <pre class="api-docs-pre"><code>{
  "tasks": [ /* task objects */ ],
  "total": 128,
  "page": 1,
  "per_page": 50,
  "total_pages": 3
}</code></pre>

                    <h3 class="h5 mt-3">Create task</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/tasks</code></p>
                    <p>JSON body:</p>
                    <pre class="api-docs-pre"><code>{
  "title": "New task",           // required
  "description": "",             // optional, max 20000 chars (site-configurable)
  "due_date": "2026-07-20",      // optional, YYYY-MM-DD
  "project_id": 3,               // optional; omit or use 0 for no project
  "priority": 1,                 // optional, 0–3 (default 0)
  "completed": false,            // optional (default false)
  "tag_ids": [1, 2]              // optional
}</code></pre>
                    <p>Returns <code>201 Created</code> with the new task object.</p>

                    <h3 class="h5 mt-3">Get task</h3>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/tasks/{id}</code></p>
                    <p>Returns a single task object.</p>

                    <h3 class="h5 mt-3">Update task</h3>
                    <p><span class="badge bg-warning text-dark">PATCH</span> <code>/api/v2/tasks/{id}</code></p>
                    <p>Send only the fields you want to change. All fields are optional:</p>
                    <pre class="api-docs-pre"><code>{
  "title": "Updated title",
  "description": "New description",
  "due_date": "2026-08-01",
  "clear_due_date": true,        // set true to remove due date
  "project_id": null,            // null or 0 clears project; number sets project
  "priority": 3,
  "completed": true,
  "tag_ids": [1]                 // replaces all tags on the task
}</code></pre>
                    <p>Returns the updated task object.</p>

                    <h3 class="h5 mt-3">Archive / restore</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/tasks/{id}/archive</code></p>
                    <p>
                      Applies the protected <code>archived</code> tag in the task’s namespace (and to subtasks).
                      Archived tasks are hidden from default lists unless you filter by that tag. Returns the updated task.
                      Requires <code>tasks:archive</code> on the project role (403 otherwise).
                    </p>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/tasks/{id}/restore</code></p>
                    <p>Removes the protected <code>archived</code> tag from the task and its subtasks. Returns the updated task.</p>

                    <h3 class="h5 mt-3">Delete task</h3>
                    <p><span class="badge bg-danger">DELETE</span> <code>/api/v2/tasks/{id}</code></p>
                    <p>Moves the task (and its subtasks) to the trash. Returns JSON with a short-lived <code>undo_token</code> (valid ~120 seconds) for the undo toast; after that the task can still be restored from the trash until it is purged (30 days by default):</p>
                    <pre class="api-docs-pre"><code>{ "ok": true, "undo_token": "…", "expires_in": 120 }</code></pre>

                    <h3 class="h5 mt-3">Bulk actions</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/tasks/bulk</code></p>
                    <pre class="api-docs-pre"><code>{
  "action": "complete",          // complete|incomplete|delete|move_project|add_tag|remove_tag|set_priority|set_due_date|set_status|set_sprint
  "task_ids": [1, 2, 3],
  "project_id": 4,               // move_project (omit/null clears project)
  "tag_id": 7,                   // add_tag / remove_tag
  "priority": 2,                 // set_priority (0-3)
  "due_date": "2026-08-01",      // set_due_date ("" clears)
  "status_id": 12,               // set_status (kanban column)
  "sprint_id": 8                 // set_sprint (0 or null = backlog)
}</code></pre>
                    <p>Returns <code>{ "ok": true, "affected": N, "action": "…" }</code>. Deletes also include <code>undo_token</code>.</p>

                    <h3 class="h5 mt-3">Undo delete</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/tasks/undo</code></p>
                    <pre class="api-docs-pre"><code>{ "undo_token": "…" }</code></pre>
                    <p>Restores tasks from the token (or from the session cookie undo buffer if no token is sent). Restores are lossless: comments, links, fields, history, and subtasks come back.</p>

                    <h3 class="h5 mt-3">Trash</h3>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/trash</code> lists trashed tasks you can restore (your own, and project tasks where your role can delete tasks), newest first. Each entry has <code>subtask_count</code> (subtasks trashed with it) and <code>purge_at</code> (when it is permanently deleted).</p>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/trash/{id}/restore</code> restores a task with the subtasks trashed alongside it. A subtask whose parent is still in the trash returns <code>409</code>; restore the parent first.</p>
                    <p><span class="badge bg-danger">DELETE</span> <code>/api/v2/trash/{id}</code> permanently deletes one trashed task; <span class="badge bg-danger">DELETE</span> <code>/api/v2/trash</code> empties your trash. Neither can be undone.</p>

                    <h3 class="h5 mt-3">Task events</h3>
                    <p><span class="badge bg-success">GET</span> <code>/api/v1/tasks/{id}/events</code></p>
                    <p>Returns a JSON array of activity entries (<code>event_type</code>, <code>label</code>, <code>metadata</code>, <code>created_at</code>). Tracked changes include title, estimate, priority, due date, parent, status, sprint, tags, and completion.</p>

                    <h3 class="h5 mt-3">Reorder tasks</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/tasks/reorder</code></p>
                    <p>
                        Updates manual sort order (<code>position</code>) for the listed tasks.
                        Listed IDs are rearranged among the slots they already occupy, so filtered lists
                        (e.g. incomplete-only) do not overwrite unrelated tasks.
                    </p>
                    <pre class="api-docs-pre"><code>{
  "task_ids": [12, 5, 9],   // required: new order for this page window
  "page": 1,                // optional; default 1
  "per_page": 50,           // optional; default 50, max 100
  "project": "3"            // optional: project id, or "none"/"0" for no project
}</code></pre>
                    <p>Returns <code>{ "ok": true }</code> on success. Relist tasks with <code>GET /api/v2/tasks</code> to read the new order.</p>

                    <h3 class="h5 mt-3">Example: list incomplete tasks</h3>
                    <pre class="api-docs-pre"><code>curl -s -H "Authorization: Bearer YOUR_API_KEY" \
  "{{ basePath }}/api/v2/tasks?status=incomplete&amp;per_page=10"</code></pre>

                    <h2 id="saved-views" class="h4 mt-4">Saved views</h2>
                    <p>
                        A saved view is a named query. Its <code>scope</code> says who can open it:
                        <code>personal</code> (only its owner, up to 50 each), <code>organization</code> (the members of
                        <code>organization_id</code>, up to 100 per organization), or <code>site</code> (everyone, up to 100).
                        Any member can share a query with their organization; its owner, admins, people who manage the
                        organization, and members whose role has <code>queries:manage</code> can change it. Site queries need
                        the <code>queries:site</code> site permission. Only the owner can move a query to another scope.
                        Which projects a query searches is part of its <code>definition</code>
                        (see <a href="#queries">Queries</a>), and everyone runs it with their own access. Older clients can
                        still send and read the flat <code>filter</code> below; the server converts it into a definition.
                    </p>

                    <h3 class="h5 mt-3">Saved view object</h3>
                    <pre class="api-docs-pre"><code>{
  "id": 12,
  "name": "Overdue work",
  "filter": {
    "project": "3",
    "status": "incomplete",
    "due": "overdue",
    "completed": "",
    "priority": "2",
    "tag": "7",
    "sort": "priority",
    "search": "release"
  },
  "scope": "organization",
  "organization_id": 4,
  "organization_name": "Platform team",
  "shared": true,
  "is_owner": true,
  "can_edit": true,
  "sort_order": 0,
  "created_at": "2026-07-14T15:44:17Z",
  "updated_at": "2026-07-14T15:44:17Z"
}</code></pre>
                    <p>
                        <code>id</code>, <code>created_at</code>, and <code>updated_at</code> are server-managed.
                        Names are trimmed, limited to 80 characters, and unique within their scope (per owner, per
                        organization, or site-wide).
                        <code>sort_order</code> must be between 0 and 2147483647.
                    </p>

                    <h3 class="h5 mt-3">Filter fields</h3>
                    <table class="table table-sm api-docs-table">
                        <thead>
                            <tr><th>Field</th><th>Accepted values</th></tr>
                        </thead>
                        <tbody>
                            <tr><td><code>project</code></td><td>Empty for all projects; a positive project ID; <code>0</code> or <code>none</code> for no project</td></tr>
                            <tr><td><code>status</code></td><td>Empty, <code>complete</code>, <code>completed</code>, or <code>incomplete</code></td></tr>
                            <tr><td><code>due</code></td><td>Empty, <code>overdue</code>, <code>today</code>, <code>week</code>, <code>through_week</code>, or <code>none</code></td></tr>
                            <tr><td><code>completed</code></td><td>Empty, or <code>week</code> for tasks completed in the last 7 days</td></tr>
                            <tr><td><code>priority</code></td><td>Empty, or <code>0</code>–<code>3</code></td></tr>
                            <tr><td><code>tag</code></td><td>Empty, a positive tag ID (project views), or a tag name (all-tasks)</td></tr>
                            <tr><td><code>sort</code></td><td>Empty for default ordering, or <code>priority</code></td></tr>
                            <tr><td><code>search</code></td><td>Any string up to 500 characters</td></tr>
                        </tbody>
                    </table>
                    <p class="text-muted small">
                        Filter values are trimmed. Named values are case-insensitive and normalized in responses;
                        for example, <code>completed</code> in <code>status</code> is returned as <code>complete</code>.
                    </p>

                    <h3 class="h5 mt-3">List and get saved views</h3>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/saved-views</code></p>
                    <p>
                        Returns an array ordered by <code>sort_order</code>, then case-insensitively by
                        <code>name</code>, then by <code>id</code>.
                    </p>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/saved-views/{id}</code></p>
                    <p>Returns one saved view. Views owned by another user return <code>404 Not Found</code>.</p>

                    <h3 class="h5 mt-3">Create a saved view</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/saved-views</code></p>
                    <pre class="api-docs-pre"><code>{
  "name": "Overdue work",
  "filter": {
    "status": "incomplete",
    "due": "overdue",
    "sort": "priority"
  },
  "sort_order": 0
}</code></pre>
                    <p>
                        <code>name</code> is required. <code>filter</code> and <code>sort_order</code> are optional.
                        Without <code>sort_order</code>, the view is placed after the user's existing views.
                        Returns <code>201 Created</code> with the new object and a <code>Location</code> header.
                    </p>

                    <h3 class="h5 mt-3">Replace or update a saved view</h3>
                    <p><span class="badge bg-info text-dark">PUT</span> <code>/api/v2/saved-views/{id}</code></p>
                    <p>
                        Requires both <code>name</code> and <code>filter</code>. <code>sort_order</code> is optional
                        and remains unchanged when omitted.
                    </p>
                    <p><span class="badge bg-warning text-dark">PATCH</span> <code>/api/v2/saved-views/{id}</code></p>
                    <p>Updates any supplied field and requires at least one of <code>name</code>, <code>filter</code>, or <code>sort_order</code>:</p>
                    <pre class="api-docs-pre"><code>{
  "sort_order": 2
}</code></pre>

                    <h3 class="h5 mt-3">Delete a saved view</h3>
                    <p><span class="badge bg-danger">DELETE</span> <code>/api/v2/saved-views/{id}</code></p>
                    <p>Returns <code>204 No Content</code> on success.</p>

                    <h3 class="h5 mt-3">Saved view validation and conflicts</h3>
                    <p>
                        Request bodies must contain one JSON object, may be at most 1 MiB, and may not contain unknown fields.
                        Duplicate names return <code>409 name_conflict</code>; going over the limit returns
                        <code>409 limit_reached</code>.
                    </p>

                    <h2 id="queries" class="h4 mt-4">Queries</h2>
                    <p>
                        A query definition picks a scope of projects, then filters it with a tree of AND/OR clauses.
                        Queries always run as the caller: results only ever include tasks the caller can open. A scope
                        lists <code>projects</code>, <code>organizations</code> (every project of theirs the caller can
                        open; the caller must belong to each), both, or neither for every project the caller can open.
                        Every project, organization, sprint, person, and custom field a
                        definition names must be one the caller can access; otherwise the request fails with
                        <code>400 invalid_query</code>, the same error whether it is missing or hidden. When a saved query
                        names something the caller has since lost access to, that part matches nothing and the results
                        list it under <code>unavailable</code>.
                    </p>
                    <pre class="api-docs-pre"><code>{
  "scope": { "projects": [], "organizations": [4], "include_personal": false, "include_archived": false, "exclude_view_only": false },
  "where": {
    "op": "and",
    "clauses": [
      { "field": "workflow_status", "operator": "in", "value": ["doing", "review"] },
      { "join": "and", "op": "or", "clauses": [
        { "field": "claimed_by", "operator": "=", "value": "@me" },
        { "join": "or", "field": "due_date", "operator": "between", "value": ["@start_of_week", "@end_of_week"] }
      ] }
    ]
  },
  "mode": "tree",
  "columns": ["id", "title", "project", "workflow_status", "due_date", "claimed_by"],
  "sort": [{ "field": "due_date", "dir": "asc" }]
}</code></pre>
                    <table class="table table-sm api-docs-table">
                        <thead>
                            <tr><th>Field</th><th>Operators</th><th>Values</th></tr>
                        </thead>
                        <tbody>
                            <tr><td><code>title</code>, <code>description</code></td><td><code>contains</code>, <code>not_contains</code>, <code>=</code>, <code>&lt;&gt;</code>, <code>is_empty</code>, <code>is_not_empty</code></td><td>Text</td></tr>
                            <tr><td><code>text</code></td><td><code>contains</code>, <code>not_contains</code></td><td>Title, description, tag name, or <code>#id</code></td></tr>
                            <tr><td><code>id</code>, <code>priority</code>, <code>estimate</code>, <code>days_in_status</code></td><td><code>=</code> <code>&lt;&gt;</code> <code>&lt;</code> <code>&lt;=</code> <code>&gt;</code> <code>&gt;=</code> <code>in</code> <code>not_in</code> <code>is_empty</code> <code>is_not_empty</code></td><td>Numbers (priority 0–3)</td></tr>
                            <tr><td><code>due_date</code>, <code>created_date</code>, <code>modified_date</code>, <code>completed_date</code>, <code>status_changed_date</code></td><td><code>between</code> (value <code>[from, to]</code>, both included), comparisons, <code>is_empty</code>, <code>is_not_empty</code></td><td><code>YYYY-MM-DD</code> or <code>@today</code>, <code>@start_of_week</code>, <code>@end_of_week</code>, <code>@start_of_month</code>, <code>@start_of_year</code>, each with an optional <code>+N</code>/<code>-N</code> days</td></tr>
                            <tr><td><code>completed</code>, <code>favorite</code>, <code>is_subtask</code>, <code>has_subtasks</code></td><td><code>=</code>, <code>&lt;&gt;</code></td><td><code>true</code> or <code>false</code></td></tr>
                            <tr><td><code>project</code></td><td><code>=</code> <code>&lt;&gt;</code> <code>in</code> <code>not_in</code> <code>is_empty</code> <code>is_not_empty</code></td><td>Project IDs (<code>is_empty</code> = no project)</td></tr>
                            <tr><td><code>claimed_by</code>, <code>reviewer</code>, <code>created_by</code></td><td>Same as project</td><td>User IDs or <code>@me</code></td></tr>
                            <tr><td><code>sprint</code></td><td>Same as project</td><td>Sprint IDs or <code>@current_sprint</code></td></tr>
                            <tr><td><code>workflow_status</code></td><td>Same as project</td><td>Status names, matched across projects</td></tr>
                            <tr><td><code>tags</code></td><td><code>in</code> (has any), <code>not_in</code> (has none), <code>is_empty</code>, <code>is_not_empty</code></td><td>Tag names</td></tr>
                            <tr><td><code>cf:&lt;key&gt;</code></td><td>Depends on the custom field's type</td><td>Custom field values</td></tr>
                        </tbody>
                    </table>
                    <p>
                        Every row in a group except the first has a <code>join</code> (<code>and</code> or <code>or</code>)
                        connecting it to the row above. “And” binds tighter than “or”: <em>A and B or C</em> means
                        <em>(A and B) or C</em>; nest a group to change that. <code>days_in_status</code> and
                        <code>status_changed_date</code> count from the task's last status move (or its creation if it
                        never moved) and are empty for tasks without a workflow status.
                    </p>
                    <p>
                        Limits: 50 clauses, groups nested 5 deep, 50 values per list, 25 columns, 3 sort keys.
                        <code>mode</code> is <code>flat</code> (every match) or <code>tree</code> (matching subtasks nested under
                        matching parents; <code>total</code> counts top-level rows). Use
                        <code>GET /api/v2/queries/options</code> to discover the fields, operators, and values available to you.
                    </p>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/queries/run</code></p>
                    <pre class="api-docs-pre"><code>{ "definition": { ... }, "page": 1, "page_size": 50 }</code></pre>
                    <p>
                        <code>page_size</code> is 1–200, or <code>-1</code> to get only <code>total</code>. Add
                        <code>project_id</code> to pin the run to one project, ignoring the definition's scope. Project-scoped
                        API keys and agent keys are always pinned to their project. Saved queries run with
                        <code>GET /api/v2/saved-views/{id}/results?page=1&amp;page_size=50</code>.
                    </p>

                    <h2 id="projects" class="h4 mt-4">Projects</h2>

                    <h3 class="h5 mt-3">List projects</h3>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/projects</code></p>
                    <p>Returns a JSON array of project objects. Shared projects include <code>role</code>, <code>role_name</code>, and <code>permissions</code>:</p>
                    <pre class="api-docs-pre"><code>[
  { "id": 1, "name": "Work", "archived": false, "role": "owner", "role_name": "Owner", "permissions": ["tasks:create", "project:manage"] },
  { "id": 2, "name": "Shared", "archived": false, "role": "qa", "role_name": "QA", "permissions": ["tasks:status", "tasks:claim"] }
]</code></pre>

                    <h3 class="h5 mt-3">Create project</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/projects</code></p>
                    <p>JSON body:</p>
                    <pre class="api-docs-pre"><code>{
  "name": "Work",
  "organization_id": 12,
  "org_import": "copy"
}</code></pre>
                    <p>
                        <code>org_import</code> is <code>copy</code> (all members, roles stay editable),
                        <code>lock</code> (all members, roles stay locked to the organization), or
                        <code>select</code> (only <code>org_import_members</code>, each with a required role).
                        Later organization invites that are accepted are copied onto <code>copy</code> and
                        <code>lock</code> projects. <code>POST /api/v2/organizations/{id}/projects/sync</code>
                        adds current members to those same boards; <code>select</code> projects are skipped.
                    </p>
                    <p>Returns <code>201 Created</code> with the project object.</p>

                    <h3 class="h5 mt-3">Rename project</h3>
                    <p><span class="badge bg-warning text-dark">PATCH</span> <code>/api/v2/projects/{id}</code></p>
                    <p>JSON body (any subset):</p>
                    <pre class="api-docs-pre"><code>{
  "name": "Renamed",
  "organization_id": 12,
  "org_import": "lock"
}</code></pre>
                    <p>
                        Returns the updated project object. Missing ids return <code>404 not_found</code>.
                        Setting <code>organization_id</code> attaches that organization: people who are not
                        imported are removed, pending invites are cancelled, and members are copied according
                        to <code>org_import</code> (<code>copy</code>, <code>lock</code>, or <code>select</code>).
                    </p>

                    <h3 class="h5 mt-3">Delete project</h3>
                    <p><span class="badge bg-danger">DELETE</span> <code>/api/v2/projects/{id}</code></p>
                    <p>Returns <code>204 No Content</code> on success. Tasks keep their data; project association is cleared by the database rules.</p>
                    <p class="text-muted small">
                        Use project IDs when creating or updating tasks.
                    </p>

                    <h3 class="h5 mt-3">Archive project</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/projects/{id}/archive</code></p>
                    <p>
                        Owner only. Marks the project archived, moves it into the Archived section,
                        and applies the protected <code>archived</code> tag to its tasks.
                        Creating or moving tasks into the project then returns <code>409 conflict</code>.
                    </p>
                    <p>Returns the updated project object with <code>archived: true</code>.</p>

                    <h3 class="h5 mt-3">Restore project</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/projects/{id}/restore</code></p>
                    <p>
                        Owner only. Returns the project to active lists, removes the protected
                        <code>archived</code> tag from its tasks, and allows new tasks again.
                    </p>
                    <p>Returns the updated project object with <code>archived: false</code>.</p>

                    <h3 class="h5 mt-3">Project roles</h3>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/project-roles</code></p>
                    <p>
                        Returns the permission catalog and site-level role templates (Owner, Editor, Viewer,
                        Developer, QA, plus any admin-created roles). Site admins manage templates at
                        <code>/api/v2/admin/project-roles</code>.
                    </p>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/projects/{id}/roles</code></p>
                    <p>
                        Assignable roles for that project (site templates plus organization overrides
                        and project-only custom roles). An organization override replaces the matching
                        site slug. Owners with <code>project:manage</code> can <code>POST</code>/<code>PATCH</code>/<code>DELETE</code>
                        custom roles built from the catalog.
                    </p>
                    <p><span class="badge bg-info text-dark">PUT</span> <code>/api/v2/projects/{id}/statuses/{statusId}/gates</code></p>
                    <pre class="api-docs-pre"><code>{
  "enter_role_slugs": ["qa"],
  "leave_role_slugs": ["qa"]
}</code></pre>
                    <p>
                        Empty arrays leave that direction unrestricted for any role with <code>tasks:status</code>.
                        Project owners and site admins always bypass gates. The owner slug is implied and omitted.
                    </p>

                    <h2 id="tags" class="h4 mt-4">Tags</h2>
                    <p>
                        Tags are either personal (inbox tasks) or scoped to a project.
                        Project tags are shared with members; creating or editing them requires <code>project:tags</code>.
                    </p>

                    <h3 class="h5 mt-3">List tags</h3>
                    <p><span class="badge bg-success">GET</span> <code>/api/v2/tags</code></p>
                    <p>
                        Optional query <code>project_id</code>: omit for all accessible tags,
                        <code>0</code> for personal tags, or a project id for that project’s tags.
                    </p>
                    <p>Returns a JSON array of tag objects:</p>
                    <pre class="api-docs-pre"><code>[
  { "id": 1, "name": "urgent", "color": "#dc3545", "project_id": 3 },
  { "id": 2, "name": "home", "color": "#198754", "project_id": null }
]</code></pre>

                    <h3 class="h5 mt-3">Create tag</h3>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/tags</code></p>
                    <p>JSON body:</p>
                    <pre class="api-docs-pre"><code>{
  "name": "errands",   // required, max 50 characters
  "project_id": 3      // optional; omit/null/0 for a personal tag
}</code></pre>
                    <p>
                        Returns <code>201 Created</code> with the tag object.
                        Names are unique per namespace (personal per user, or per project), case-insensitive;
                        if a tag with the same name already exists in that namespace, that tag is returned.
                        Creating a project tag requires <code>project:tags</code> (<code>403</code> otherwise).
                    </p>

                    <h3 class="h5 mt-3">Update tag</h3>
                    <p><span class="badge bg-warning text-dark">PATCH</span> <code>/api/v2/tags/{id}</code></p>
                    <p>JSON body (at least one field required; omit a field to leave it unchanged):</p>
                    <pre class="api-docs-pre"><code>{
  "name": "renamed",   // optional, max 50 characters
  "color": "#dc3545"   // optional, max 20 characters (CSS color)
}</code></pre>
                    <p>
                        Returns the updated tag object. Duplicate names in the same namespace return
                        <code>400 invalid_request</code>. Missing <code>project:tags</code> returns <code>403</code>.
                        Protected system tags cannot be renamed or recolored.
                    </p>

                    <h3 class="h5 mt-3">Delete tag</h3>
                    <p><span class="badge bg-danger">DELETE</span> <code>/api/v2/tags/{id}</code></p>
                    <p>Removes the tag and its associations on tasks. Returns <code>204 No Content</code> on success. Project tags may be deleted by members with <code>project:tags</code>.</p>

                    <p class="text-muted small mb-0">
                        Pass <code>tag_ids</code> when creating or updating tasks to assign tags from the task’s namespace
                        (that project, or personal tags for inbox tasks).
                    </p>

                    <h2 id="images" class="h4 mt-4">Images</h2>
                    <p>
                        Image uploads are available when an admin has configured hosting under Admin → Image hosting
                        (<code>s3</code> or <code>local</code>). JPEG, PNG, GIF, and WebP are accepted.
                        Size is limited by <code>image_max_bytes</code> (default 5&nbsp;MiB).
                    </p>
                    <p><span class="badge bg-primary">POST</span> <code>/api/v2/images</code></p>
                    <p>Multipart form field <code>file</code>. Returns <code>201 Created</code>:</p>
                    <pre class="api-docs-pre"><code>{
  "url": "https://cdn.example.com/aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee.png",
  "content_type": "image/png",
  "size": 67,
  "filename": "dot.png",
  "key": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee.png"
}</code></pre>
                    <p>
                        Local uploads are also readable at <code>/uploads/{key}</code>.
                        If hosting is disabled the API returns <code>400 not_configured</code>.
                    </p>
                </div>
            </div>
        </div>
</template>
