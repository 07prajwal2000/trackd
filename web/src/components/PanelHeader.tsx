import { Button, Group, Stack, Text, Title } from '@mantine/core'
import type { ReactNode } from 'react'

interface PanelHeaderProps {
  title: string
  description: string
  actionLabel?: string
  onAction?: () => void
  icon?: ReactNode
}

export function PanelHeader({ title, description, actionLabel, onAction, icon }: PanelHeaderProps) {
  return <Group justify="space-between" align="flex-start" mb="xl">
    <Stack gap={3}>
      <Group gap="xs"><Title order={2}>{title}</Title>{icon}</Group>
      <Text c="dimmed">{description}</Text>
    </Stack>
    {actionLabel && onAction ? <Button onClick={onAction}>{actionLabel}</Button> : null}
  </Group>
}
