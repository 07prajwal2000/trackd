import { ActionIcon, Button, Group, Menu, Modal, Paper, SimpleGrid, Stack, Text, TextInput, Textarea } from '@mantine/core'
import { IconDots, IconEdit, IconNote, IconPlus, IconSearch, IconTrash } from '@tabler/icons-react'
import { useEffect, useMemo, useState } from 'react'
import { api } from '../../api/client'
import type { ScratchpadEntry } from '../../api/types'
import { PanelHeader } from '../../components/PanelHeader'
import { ResourceState } from '../../components/ResourceState'
import { useAsyncData } from '../../hooks/useAsyncData'

export function ScratchpadView({ initialEntryID, onInitialEntryClosed }: { initialEntryID?: string; onInitialEntryClosed?: () => void }) {
  const { data: entries = [], error, loading, reload } = useAsyncData(api.listScratchpad)
  const [editor, setEditor] = useState<ScratchpadEntry | 'new' | null>(null); const [actionError, setActionError] = useState<string>(); const [query, setQuery] = useState(''); const [openedInitialEntryID, setOpenedInitialEntryID] = useState<string>()
  const visibleEntries = useMemo(() => entries.filter((entry) => entry.body.toLocaleLowerCase().includes(query.toLocaleLowerCase())), [entries, query])
  useEffect(() => { if (!initialEntryID || openedInitialEntryID === initialEntryID) return; const target = entries.find((entry) => entry.id === initialEntryID); if (target) { setEditor(target); setOpenedInitialEntryID(initialEntryID) } }, [entries, initialEntryID, openedInitialEntryID])
  useEffect(() => { if (!initialEntryID) setOpenedInitialEntryID(undefined) }, [initialEntryID])
  function closeEditor() { setEditor(null); if (initialEntryID) onInitialEntryClosed?.() }
  async function remove(entry: ScratchpadEntry) { if (!window.confirm('Delete this note? This cannot be undone.')) return; try { await api.deleteScratchpad(entry); await reload() } catch (cause) { setActionError(cause instanceof Error ? cause.message : 'Could not delete note') } }
  return <><PanelHeader title="Scratchpad" description="Fast, durable notes for decisions, prompts, and hand-offs between you and your agents." actionLabel="New note" onAction={() => setEditor('new')} />
    <Group justify="space-between" mb="lg" wrap="wrap"><TextInput value={query} onChange={(event) => setQuery(event.currentTarget.value)} placeholder="Search notes…" leftSection={<IconSearch size={16} />} w={{ base: '100%', sm: 300 }} /><Text size="sm" c="dimmed">{entries.length} {entries.length === 1 ? 'note' : 'notes'}</Text></Group>
    {actionError ? <Text c="red" mb="md">{actionError}</Text> : null}
    <ResourceState loading={loading} error={error} empty={entries.length === 0} emptyTitle="Your scratchpad is clear" emptyDescription="Add a note for decisions, prompts, or hand-offs you want agents to retain."><SimpleGrid cols={{ base: 1, xs: 2, lg: 3 }} spacing="lg">{visibleEntries.map((entry) => <Paper key={entry.id} p="lg" radius="sm" className="sticky-note" role="button" tabIndex={0} aria-label="Open note for editing" onClick={() => setEditor(entry)} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); setEditor(entry) } }}><Group justify="space-between" align="flex-start"><IconNote size={20} stroke={1.7} /><Menu shadow="md" width={155} position="bottom-end"><Menu.Target><ActionIcon aria-label="Actions for note" variant="subtle" color="dark" onClick={(event) => event.stopPropagation()}><IconDots size={18} /></ActionIcon></Menu.Target><Menu.Dropdown><Menu.Item leftSection={<IconEdit size={15} />} onClick={(event) => { event.stopPropagation(); setEditor(entry) }}>Edit note</Menu.Item><Menu.Divider /><Menu.Item color="red" leftSection={<IconTrash size={15} />} onClick={(event) => { event.stopPropagation(); void remove(entry) }}>Delete note</Menu.Item></Menu.Dropdown></Menu></Group><Text mt="md" lineClamp={6} style={{ whiteSpace: 'pre-wrap' }} lh={1.55}>{entry.body || <Text span c="dimmed" fs="italic">Empty note</Text>}</Text><Text size="xs" c="dimmed" mt="auto" pt="lg">Updated {new Date(entry.updatedAt).toLocaleDateString()}</Text></Paper>)}</SimpleGrid>{visibleEntries.length === 0 ? <Text c="dimmed" ta="center" py="xl">No notes match “{query}”.</Text> : null}</ResourceState>
    <ScratchpadEditor entry={editor} onClose={closeEditor} onSaved={async () => { closeEditor(); await reload() }} />
  </>
}

function ScratchpadEditor({ entry, onClose, onSaved }: { entry: ScratchpadEntry | 'new' | null; onClose: () => void; onSaved: () => Promise<void> }) {
  const [body, setBody] = useState(''); const [error, setError] = useState<string>(); const [saving, setSaving] = useState(false)
  useEffect(() => { setBody(entry && entry !== 'new' ? entry.body : ''); setError(undefined) }, [entry])
  async function save() { if (!body.trim()) { setError('Write something before saving the note.'); return }; setSaving(true); setError(undefined); try { if (entry === 'new') await api.createScratchpad(body); else if (entry) await api.updateScratchpad(entry, body); await onSaved() } catch (cause) { setError(cause instanceof Error ? cause.message : 'Could not save note') } finally { setSaving(false) } }
  return <Modal opened={entry !== null} onClose={onClose} title={entry === 'new' ? 'New note' : 'Edit note'} centered size="lg"><Stack><Textarea label="Note" description="Use this for temporary ideas worth retaining locally." value={body} onChange={(event) => setBody(event.currentTarget.value)} minRows={12} autoFocus autosize />{error ? <Text c="red" size="sm">{error}</Text> : null}<Group justify="flex-end"><Button variant="default" onClick={onClose}>Cancel</Button><Button loading={saving} onClick={() => void save()} leftSection={<IconPlus size={16} />}>{entry === 'new' ? 'Save note' : 'Save changes'}</Button></Group></Stack></Modal>
}
