import { ActionIcon, Badge, Button, Group, Menu, Modal, Paper, Select, Stack, Table, Text, TextInput, Textarea, Tooltip } from '@mantine/core'
import { IconCopy, IconDots, IconExternalLink, IconPencil, IconPlus, IconSearch, IconTrash } from '@tabler/icons-react'
import { useEffect, useMemo, useState } from 'react'
import { api, priorities, statuses } from '../../api/client'
import type { Issue, IssuePriority, IssueStatus } from '../../api/types'
import { PanelHeader } from '../../components/PanelHeader'
import { ResourceState } from '../../components/ResourceState'
import { useAsyncData } from '../../hooks/useAsyncData'

const priorityColor: Record<IssuePriority, string> = { low: 'gray', medium: 'blue', high: 'orange', urgent: 'red' }
const statusColor: Record<IssueStatus, string> = { open: 'blue', in_progress: 'violet', done: 'teal', closed: 'gray' }

export function IssuesView({ onOpenIssue }: { onOpenIssue: (issue: Issue) => void }) {
  const { data: issues = [], error, loading, reload } = useAsyncData(api.listIssues)
  const [editor, setEditor] = useState<Issue | 'new' | null>(null)
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState<string | null>('active')
  const [actionError, setActionError] = useState<string>()
  const visibleIssues = useMemo(() => issues.filter((issue) => {
    const matchesQuery = `${issue.key} ${issue.title} ${issue.description}`.toLocaleLowerCase().includes(query.toLocaleLowerCase())
    const matchesStatus = status === 'active' ? issue.status === 'open' || issue.status === 'in_progress' : status === 'all' || issue.status === status
    return matchesQuery && matchesStatus
  }), [issues, query, status])
  const activeCount = issues.filter((issue) => issue.status === 'open' || issue.status === 'in_progress').length

  async function remove(issue: Issue) {
    if (!window.confirm(`Delete ${issue.key}: “${issue.title}”? This cannot be undone.`)) return
    try { await api.deleteIssue(issue); await reload() } catch (cause) { setActionError(cause instanceof Error ? cause.message : 'Could not delete issue') }
  }
  async function copyKey(issue: Issue) { try { await navigator.clipboard.writeText(issue.key) } catch { setActionError('Could not copy the issue key') } }

  return <>
    <PanelHeader title="Issues" description="Plan and retain the context behind your project work." actionLabel="Create issue" onAction={() => setEditor('new')} />
    <Paper withBorder radius="lg" p="md" mb="md"><Group justify="space-between" align="flex-end" wrap="wrap"><Group gap="xl"><Stack gap={0}><Text size="xs" c="dimmed" tt="uppercase" fw={700}>Active</Text><Text fw={800} size="xl">{activeCount}</Text></Stack><Stack gap={0}><Text size="xs" c="dimmed" tt="uppercase" fw={700}>Total issues</Text><Text fw={800} size="xl">{issues.length}</Text></Stack></Group><Group wrap="wrap"><TextInput value={query} onChange={(event) => setQuery(event.currentTarget.value)} placeholder="Filter issues…" leftSection={<IconSearch size={16} />} w={220} /><Select aria-label="Filter issues by status" value={status} onChange={setStatus} data={[{ value: 'active', label: 'Active issues' }, { value: 'all', label: 'All statuses' }, ...statuses]} w={150} /></Group></Group></Paper>
    {actionError ? <Text c="red" mb="md">{actionError}</Text> : null}
    <ResourceState loading={loading} error={error} empty={issues.length === 0} emptyTitle="No issues yet" emptyDescription="Create an issue to retain the work and context that should not leave this project.">
      <Paper withBorder radius="lg" className="issues-table-wrap"><Table highlightOnHover verticalSpacing="md" horizontalSpacing="md"><Table.Thead><Table.Tr><Table.Th>Issue</Table.Th><Table.Th visibleFrom="sm">Priority</Table.Th><Table.Th>Status</Table.Th><Table.Th w={54}><Text span className="sr-only">Actions</Text></Table.Th></Table.Tr></Table.Thead><Table.Tbody>{visibleIssues.map((issue) => <Table.Tr className="issue-table-row" key={issue.id} onClick={() => onOpenIssue(issue)}>
        <Table.Td><Stack gap={4}><Group gap="xs"><Badge variant="light" color="gray" size="sm">{issue.key}</Badge><Button variant="transparent" p={0} h="auto" color="dark" className="issue-title" onClick={() => onOpenIssue(issue)}>{issue.title}</Button></Group>{issue.description ? <Text size="sm" c="dimmed" lineClamp={1}>{issue.description}</Text> : <Text size="sm" c="dimmed" fs="italic">No description</Text>}</Stack></Table.Td>
        <Table.Td visibleFrom="sm"><Badge color={priorityColor[issue.priority]} variant="light">{issue.priority}</Badge></Table.Td>
        <Table.Td><Badge color={statusColor[issue.status]} variant="light">{issue.status.replace('_', ' ')}</Badge></Table.Td>
        <Table.Td onClick={(event) => event.stopPropagation()}><Menu shadow="md" width={174} position="bottom-end"><Menu.Target><ActionIcon aria-label={`Actions for ${issue.key}`} variant="subtle" color="gray"><IconDots size={18} /></ActionIcon></Menu.Target><Menu.Dropdown><Menu.Label>{issue.key}</Menu.Label><Menu.Item leftSection={<IconPencil size={15} />} onClick={() => setEditor(issue)}>Edit issue</Menu.Item><Menu.Item leftSection={<IconCopy size={15} />} onClick={() => void copyKey(issue)}>Copy issue key</Menu.Item><Menu.Item leftSection={<IconExternalLink size={15} />} onClick={() => window.open(`/issues/${issue.key}`, '_blank', 'noopener,noreferrer')}>Open in new tab</Menu.Item><Menu.Divider /><Menu.Item color="red" leftSection={<IconTrash size={15} />} onClick={() => void remove(issue)}>Delete issue</Menu.Item></Menu.Dropdown></Menu></Table.Td>
      </Table.Tr>)}</Table.Tbody></Table>{visibleIssues.length === 0 ? <Text c="dimmed" ta="center" py="xl">No issues match this view.</Text> : null}</Paper>
    </ResourceState>
    <IssueEditor issue={editor} onClose={() => setEditor(null)} onSaved={async () => { setEditor(null); await reload() }} />
  </>
}

export function IssueEditor({ issue, onClose, onSaved }: { issue: Issue | 'new' | null; onClose: () => void; onSaved: () => Promise<void> }) {
  const [title, setTitle] = useState(''); const [description, setDescription] = useState(''); const [status, setStatus] = useState<IssueStatus>('open'); const [priority, setPriority] = useState<IssuePriority>('medium'); const [error, setError] = useState<string>(); const [saving, setSaving] = useState(false)
  const opened = issue !== null
  useEffect(() => { if (issue && issue !== 'new') { setTitle(issue.title); setDescription(issue.description); setStatus(issue.status); setPriority(issue.priority) } if (issue === 'new') { setTitle(''); setDescription(''); setStatus('open'); setPriority('medium') } setError(undefined) }, [issue])
  async function save() { if (!title.trim()) { setError('Give the issue a concise title.'); return }; setSaving(true); setError(undefined); try { if (issue === 'new') await api.createIssue({ title, description, status, priority }); else if (issue) await api.updateIssue(issue, { title, description, status, priority }); await onSaved() } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not save issue') } finally { setSaving(false) } }
  return <Modal opened={opened} onClose={onClose} title={issue === 'new' ? 'Create issue' : issue ? `Edit ${issue.key}` : 'Edit issue'} centered size="lg"><Stack gap="md"><TextInput label="Title" description="A short, actionable description of the work." value={title} onChange={(event) => setTitle(event.currentTarget.value)} autoFocus required /><Textarea label="Description" description="Context that helps you or an agent pick this up later." value={description} onChange={(event) => setDescription(event.currentTarget.value)} minRows={7} autosize /><Group grow><Select label="Status" value={status} onChange={(value) => value && setStatus(value as IssueStatus)} data={statuses} /><Select label="Priority" value={priority} onChange={(value) => value && setPriority(value as IssuePriority)} data={priorities} /></Group>{error ? <Text c="red" size="sm">{error}</Text> : null}<Group justify="flex-end"><Button variant="default" onClick={onClose}>Cancel</Button><Button onClick={() => void save()} loading={saving} leftSection={<IconPlus size={16} />}>{issue === 'new' ? 'Create issue' : 'Save changes'}</Button></Group></Stack></Modal>
}
