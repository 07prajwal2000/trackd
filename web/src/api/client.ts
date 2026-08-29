import type { AppSettings, Issue, IssueComment, IssuePriority, IssueStatus, MCPTool, ScratchpadEntry, SearchResult, SemanticSearchStatus, StoredFile } from './types'

export class APIError extends Error {}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
	const headers = new Headers(init?.headers)
	if (init?.body && !(init.body instanceof FormData)) headers.set('Content-Type', 'application/json')
  const response = await fetch(path, {
    headers,
    ...init,
  })
  if (!response.ok) {
    const body = await response.json().catch(() => ({ error: response.statusText })) as { error?: string }
    throw new APIError(body.error ?? `Request failed (${response.status})`)
  }
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

export const api = {
  settings: () => request<AppSettings>('/api/v1/settings'),
  mcpTools: () => request<MCPTool[]>('/api/v1/mcp/tools'),
  listIssues: () => request<Issue[]>('/api/v1/issues'),
  getIssue: (key: string) => request<Issue>(`/api/v1/issue-key/${encodeURIComponent(key)}`),
  createIssue: (input: Pick<Issue, 'title' | 'description' | 'status' | 'priority'>) => request<Issue>('/api/v1/issues', { method: 'POST', body: JSON.stringify(input) }),
  updateIssue: (issue: Issue, values: Partial<Pick<Issue, 'title' | 'description' | 'status' | 'priority'>>) => request<Issue>(`/api/v1/issues/${issue.id}`, { method: 'PATCH', body: JSON.stringify({ ...values, version: issue.version }) }),
  deleteIssue: (issue: Issue) => request<void>(`/api/v1/issues/${issue.id}?version=${issue.version}`, { method: 'DELETE' }),
  listIssueComments: (issue: Issue) => request<IssueComment[]>(`/api/v1/issues/${issue.id}/comments`),
  createIssueComment: (issue: Issue, body: string) => request<IssueComment>(`/api/v1/issues/${issue.id}/comments`, { method: 'POST', body: JSON.stringify({ body }) }),
  listScratchpad: () => request<ScratchpadEntry[]>('/api/v1/scratchpad'),
  createScratchpad: (body: string) => request<ScratchpadEntry>('/api/v1/scratchpad', { method: 'POST', body: JSON.stringify({ body }) }),
  updateScratchpad: (entry: ScratchpadEntry, body: string) => request<ScratchpadEntry>(`/api/v1/scratchpad/${entry.id}`, { method: 'PATCH', body: JSON.stringify({ body, version: entry.version }) }),
  deleteScratchpad: (entry: ScratchpadEntry) => request<void>(`/api/v1/scratchpad/${entry.id}?version=${entry.version}`, { method: 'DELETE' }),
  listFiles: () => request<StoredFile[]>('/api/v1/files'),
  search: (query: string) => request<SearchResult[]>(`/api/v1/search?q=${encodeURIComponent(query)}`),
  semanticSearchStatus: () => request<SemanticSearchStatus>('/api/v1/search/status'),
  createFile: (input: Pick<StoredFile, 'path' | 'content' | 'mediaType'>) => request<StoredFile>('/api/v1/files', { method: 'POST', body: JSON.stringify(input) }),
  uploadFile: (file: File, path?: string) => { const form = new FormData(); form.set('file', file); if (path) form.set('path', path); return request<StoredFile>('/api/v1/files/upload', { method: 'POST', body: form }) },
  updateFile: (file: StoredFile, values: Partial<Pick<StoredFile, 'path' | 'content' | 'mediaType'>>) => request<StoredFile>(`/api/v1/files/${file.id}`, { method: 'PATCH', body: JSON.stringify({ ...values, version: file.version }) }),
  deleteFile: (file: StoredFile) => request<void>(`/api/v1/files/${file.id}?version=${file.version}`, { method: 'DELETE' }),
}

export const statuses: { value: IssueStatus; label: string }[] = [
  { value: 'open', label: 'Open' },
  { value: 'in_progress', label: 'In progress' },
  { value: 'done', label: 'Done' },
  { value: 'closed', label: 'Closed' },
]

export const priorities: { value: IssuePriority; label: string }[] = [
  { value: 'low', label: 'Low' },
  { value: 'medium', label: 'Medium' },
  { value: 'high', label: 'High' },
  { value: 'urgent', label: 'Urgent' },
]
