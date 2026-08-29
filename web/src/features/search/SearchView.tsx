import { Alert, Badge, Button, Group, Paper, Stack, Text, TextInput, Title } from '@mantine/core'
import { IconArrowRight, IconBrain, IconSearch } from '@tabler/icons-react'
import { useEffect, useState, type FormEvent } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { api } from '../../api/client'
import type { SearchResult, SemanticSearchStatus } from '../../api/types'

export function SearchView() {
  const [searchParams, setSearchParams] = useSearchParams(); const navigate = useNavigate(); const activeQuery = searchParams.get('q') ?? ''
  const [query, setQuery] = useState(activeQuery); const [results, setResults] = useState<SearchResult[]>([]); const [loading, setLoading] = useState(false); const [error, setError] = useState<string>(); const [semantic, setSemantic] = useState<SemanticSearchStatus>()
  useEffect(() => { let cancelled = false; void api.semanticSearchStatus().then((status) => { if (!cancelled) setSemantic(status) }).catch(() => undefined); if (!activeQuery.trim()) { setQuery(activeQuery); setResults([]); return () => { cancelled = true } }; setQuery(activeQuery); setLoading(true); setError(undefined); void api.search(activeQuery).then((found) => { if (!cancelled) setResults(found) }).catch((cause) => { if (!cancelled) setError(cause instanceof Error ? cause.message : 'Search failed') }).finally(() => { if (!cancelled) setLoading(false) }); return () => { cancelled = true } }, [activeQuery])
  function submit(event: FormEvent) { event.preventDefault(); const normalized = query.trim(); setSearchParams(normalized ? { q: normalized } : {}) }
  function open(result: SearchResult) { if (result.issueKey) { navigate(`/issues/${result.issueKey}`); return } if (result.resourceType === 'file') { navigate(`/files?file=${encodeURIComponent(result.resourceId)}`); return } if (result.resourceType === 'scratchpad') { navigate(`/scratchpad?note=${encodeURIComponent(result.resourceId)}`) } }
  const semanticMessage = semantic && semantic.state !== 'ready' ? semantic.message ?? 'Semantic search is preparing.' : undefined
  return <Stack gap="lg"><Stack gap={3}><Title order={2}>Search project knowledge</Title><Text c="dimmed">Exact matches, typo-tolerant matching, and local semantic results across issues, comments, notes, and files.</Text></Stack>
    {semanticMessage ? <Alert color={semantic?.state === 'failed' || semantic?.state === 'unavailable' ? 'yellow' : 'blue'} variant="light" icon={<IconBrain size={18} />} title={semantic?.state === 'downloading' ? 'Preparing semantic search' : 'Semantic search status'}>{semanticMessage}</Alert> : null}
    <form onSubmit={submit}><Group align="flex-end"><TextInput value={query} onChange={(event) => setQuery(event.currentTarget.value)} placeholder="Try “agent handoff”, “authentication bug”, or a file name…" leftSection={<IconSearch size={17} />} flex={1} autoFocus /><Button type="submit">Search</Button></Group></form>
    {loading ? <Text c="dimmed">Searching local project knowledge…</Text> : null}{error ? <Text c="red">{error}</Text> : null}{!loading && activeQuery && !error && results.length === 0 ? <Paper withBorder radius="lg" p="xl"><Text c="dimmed" ta="center">No results for “{activeQuery}”. Try fewer words or another phrasing.</Text></Paper> : null}
    <Stack gap="sm">{results.map((result) => <Paper withBorder radius="lg" p="md" key={`${result.resourceType}-${result.resourceId}`} className="search-result" role="button" tabIndex={0} aria-label={`Open ${result.title}`} onClick={() => open(result)} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); open(result) } }}><Group justify="space-between" align="flex-start" wrap="nowrap"><Stack gap={5} flex={1}><Group gap="xs"><Badge variant="light">{result.resourceType}</Badge>{result.issueKey ? <Badge variant="outline" color="gray">{result.issueKey}</Badge> : null}</Group><Text fw={700}>{result.title}</Text>{result.snippet ? <Text c="dimmed" size="sm">{result.snippet}</Text> : null}</Stack><Button variant="subtle" size="compact-sm" rightSection={<IconArrowRight size={15} />}>Open</Button></Group></Paper>)}</Stack>
  </Stack>
}
