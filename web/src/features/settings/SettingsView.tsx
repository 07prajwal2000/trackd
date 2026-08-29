import { Accordion, Alert, Badge, Button, Code, CopyButton, Group, Paper, Stack, Switch, Text, Title, Tooltip } from '@mantine/core'
import { IconCheck, IconCopy, IconServer, IconShieldLock, IconSunMoon, IconTools } from '@tabler/icons-react'
import { useMantineColorScheme } from '@mantine/core'
import { api } from '../../api/client'
import { useAsyncData } from '../../hooks/useAsyncData'

export function SettingsView() {
  const { data: settings, loading, error } = useAsyncData(api.settings)
  const { data: tools, loading: toolsLoading, error: toolsError } = useAsyncData(api.mcpTools)
  const { colorScheme, setColorScheme } = useMantineColorScheme()
  const dark = colorScheme === 'dark'

  return <Stack gap="lg" maw={780}>
    <Stack gap={3}><Title order={2}>Settings</Title><Text c="dimmed">Local connection details and portal preferences for this project.</Text></Stack>
    <Paper withBorder radius="lg" p="lg"><Group justify="space-between" align="center" wrap="nowrap"><Group align="flex-start" wrap="nowrap"><IconSunMoon size={22} /><Stack gap={2}><Text fw={700}>Appearance</Text><Text size="sm" c="dimmed">Choose a comfortable portal theme. Your choice is saved in this browser.</Text></Stack></Group><Switch checked={dark} onChange={(event) => setColorScheme(event.currentTarget.checked ? 'dark' : 'light')} onLabel="Dark" offLabel="Light" aria-label="Toggle dark theme" /></Group></Paper>
    <Paper withBorder radius="lg" p="lg">
      <Group align="flex-start" wrap="nowrap"><IconServer size={22} /><Stack gap="sm" flex={1}><Stack gap={2}><Group gap="xs"><Text fw={700}>MCP server</Text><Badge color="green" variant="light">Local</Badge></Group><Text size="sm" c="dimmed">Use this Streamable HTTP URL to connect coding agents to this project only.</Text></Stack>
        {loading ? <Text size="sm" c="dimmed">Loading connection details…</Text> : null}
        {error ? <Alert color="red" variant="light">Could not load the MCP URL: {error}</Alert> : null}
        {settings ? <Group gap="xs" wrap="nowrap"><Code block flex={1} className="mcp-url">{settings.mcpUrl}</Code><CopyButton value={settings.mcpUrl}>{({ copied, copy }) => <Tooltip label={copied ? 'Copied' : 'Copy URL'}><Button variant="default" onClick={copy} aria-label="Copy MCP URL" px="sm">{copied ? <IconCheck size={17} /> : <IconCopy size={17} />}</Button></Tooltip>}</CopyButton></Group> : null}
        {settings ? <Stack gap={6}><Text size="sm" fw={600}>Example configuration</Text><Code block className="mcp-config">{JSON.stringify({ mcpServers: { trackd: { url: settings.mcpUrl } } }, null, 2)}</Code><Text size="xs" c="dimmed">This server is bound to your computer by default. Each running project has its own database and MCP endpoint.</Text></Stack> : null}
      </Stack></Group>
    </Paper>
    <Paper withBorder radius="lg" p="lg"><Group gap="sm" mb="sm"><IconTools size={22} /><Stack gap={1}><Text fw={700}>Available MCP tools</Text><Text size="sm" c="dimmed">{tools ? `${tools.length} tools available to connected agents.` : 'Tools exposed by this project’s MCP server.'}</Text></Stack></Group>
      {toolsError ? <Alert color="red" variant="light">Could not load the MCP tool list: {toolsError}</Alert> : null}
      {toolsLoading ? <Text size="sm" c="dimmed">Loading tools…</Text> : null}
      {tools ? <Accordion variant="separated" radius="md"><Accordion.Item value="tools"><Accordion.Control>Show available tools</Accordion.Control><Accordion.Panel><Stack gap="sm">{tools.map((tool) => <Group key={tool.name} align="flex-start" wrap="nowrap"><Code>{tool.name}</Code><Text size="sm" c="dimmed" pt={2}>{tool.description}</Text></Group>)}</Stack></Accordion.Panel></Accordion.Item></Accordion> : null}
    </Paper>
    <Paper withBorder radius="lg" p="lg"><Group align="flex-start" wrap="nowrap"><IconShieldLock size={22} /><Stack gap={2}><Text fw={700}>Local data boundary</Text><Text size="sm" c="dimmed">Issues, agent comments, notes, files, search indexes, and semantic embeddings stay in this project’s local SQLite database.</Text></Stack></Group></Paper>
  </Stack>
}
