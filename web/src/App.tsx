import { ActionIcon, AppShell, Box, Burger, Group, NavLink as MantineNavLink, Text, TextInput, Tooltip, useMantineColorScheme } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconChecklist, IconFileText, IconMoon, IconNotes, IconSearch, IconSettings, IconSun } from '@tabler/icons-react'
import { BrowserRouter, Navigate, Route, Routes, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { useState, type FormEvent } from 'react'
import type { Issue } from './api/types'
import { FilesView } from './features/files/FilesView'
import { IssueDetailView } from './features/issues/IssueDetailView'
import { IssuesView } from './features/issues/IssuesView'
import { ScratchpadView } from './features/scratchpad/ScratchpadView'
import { SearchView } from './features/search/SearchView'
import { SettingsView } from './features/settings/SettingsView'

const navigation: { path: string; label: string; icon: typeof IconChecklist }[] = [
  { path: '/issues', label: 'Issues', icon: IconChecklist },
  { path: '/scratchpad', label: 'Scratchpad', icon: IconNotes },
  { path: '/files', label: 'Files', icon: IconFileText },
  { path: '/settings', label: 'Settings', icon: IconSettings },
]

export default function App() {
  return <BrowserRouter><Portal /></BrowserRouter>
}

function Portal() {
  const [opened, { toggle, close }] = useDisclosure()
  const location = useLocation()
  const navigate = useNavigate()
  const { colorScheme, setColorScheme } = useMantineColorScheme()
  const [search, setSearch] = useState('')
  function submitSearch(event: FormEvent) { event.preventDefault(); const query = search.trim(); navigate(query ? `/search?q=${encodeURIComponent(query)}` : '/search') }

  return <AppShell header={{ height: 64 }} navbar={{ width: 248, breakpoint: 'sm', collapsed: { mobile: !opened } }} padding="xl">
    <AppShell.Header className="topbar" px="lg"><Group h="100%" justify="space-between"><Group gap="sm"><Burger opened={opened} onClick={toggle} hiddenFrom="sm" size="sm" /><Group gap="xs"><img className="brand-logo" src="/trackd-logo.png" alt="trackd" /><Box visibleFrom="xs"><Text fw={800} lh={1}>trackd</Text><Text size="xs" c="dimmed">Local project workspace</Text></Box></Group></Group><Group gap="xs" wrap="nowrap"><Box component="form" onSubmit={submitSearch} w={{ base: 160, sm: 320, md: 400 }}><TextInput value={search} onChange={(event) => setSearch(event.currentTarget.value)} placeholder="Search issues, notes, and files…" aria-label="Search project knowledge" leftSection={<IconSearch size={17} />} radius="md" /></Box><Tooltip label={colorScheme === 'dark' ? 'Use light theme' : 'Use dark theme'}><ActionIcon variant="subtle" color="gray" onClick={() => setColorScheme(colorScheme === 'dark' ? 'light' : 'dark')} aria-label="Toggle theme">{colorScheme === 'dark' ? <IconSun size={18} /> : <IconMoon size={18} />}</ActionIcon></Tooltip></Group></Group></AppShell.Header>
    <AppShell.Navbar p="sm" className="sidebar"><Text size="xs" fw={700} c="dimmed" tt="uppercase" px="sm" mb="xs">Workspace</Text><Box>{navigation.map(({ path, label, icon: Icon }) => <MantineNavLink key={path} active={location.pathname === path || location.pathname.startsWith(`${path}/`)} label={label} leftSection={<Icon size={18} stroke={1.8} />} onClick={() => { navigate(path); close() }} />)}</Box><Box mt="auto" px="sm" pb="sm"><Text size="xs" c="dimmed">Private by default · stored locally</Text></Box></AppShell.Navbar>
    <AppShell.Main><Box className="page-frame"><Routes><Route path="/" element={<Navigate to="/issues" replace />} /><Route path="/issues" element={<IssuesPage />} /><Route path="/issues/:issueKey" element={<IssuePage />} /><Route path="/scratchpad" element={<ScratchpadPage />} /><Route path="/files" element={<FilesPage />} /><Route path="/search" element={<SearchView />} /><Route path="/settings" element={<SettingsView />} /><Route path="*" element={<Navigate to="/issues" replace />} /></Routes></Box></AppShell.Main>
  </AppShell>
}

function IssuesPage() {
  const navigate = useNavigate()
  return <IssuesView onOpenIssue={(issue: Issue) => navigate(`/issues/${issue.key}`)} />
}

function IssuePage() {
  const navigate = useNavigate()
  const { issueKey = '' } = useParams()
  return <IssueDetailView issueKey={issueKey} onBack={() => navigate('/issues')} onDeleted={() => navigate('/issues', { replace: true })} />
}

function ScratchpadPage() { const [params, setParams] = useSearchParams(); return <ScratchpadView initialEntryID={params.get('note') ?? undefined} onInitialEntryClosed={() => setParams({}, { replace: true })} /> }
function FilesPage() { const [params, setParams] = useSearchParams(); return <FilesView initialFileID={params.get('file') ?? undefined} onInitialFileClosed={() => setParams({}, { replace: true })} /> }
