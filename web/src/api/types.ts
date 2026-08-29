export type IssueStatus = 'open' | 'in_progress' | 'done' | 'closed'
export type IssuePriority = 'low' | 'medium' | 'high' | 'urgent'

export interface Issue {
	 number: number
	 key: string
  id: string
  title: string
  description: string
  status: IssueStatus
  priority: IssuePriority
  createdAt: string
  updatedAt: string
  version: number
}

export interface IssueComment {
	 id: string
	 issueId: string
	 body: string
	 authorKind: 'user' | 'agent'
	 authorName: string
	 createdAt: string
}

export interface SearchResult {
	resourceType: 'issue' | 'comment' | 'scratchpad' | 'file'
	resourceId: string
	issueKey?: string
	title: string
	snippet: string
	score: number
}

export interface SemanticSearchStatus {
  state: 'starting' | 'downloading' | 'loading' | 'warming' | 'indexing' | 'ready' | 'unavailable' | 'failed'
  message?: string
}

export interface AppSettings {
  mcpUrl: string
}

export interface MCPTool {
  name: string
  description: string
}

export interface ScratchpadEntry {
  id: string
  body: string
  createdAt: string
  updatedAt: string
  version: number
}

export interface StoredFile {
  id: string
  path: string
  content: string
  mediaType: string
  createdAt: string
  updatedAt: string
  version: number
}
