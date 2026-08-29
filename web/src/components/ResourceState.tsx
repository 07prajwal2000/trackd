import { Alert, Center, Loader, Stack, Text } from '@mantine/core'
import type { ReactNode } from 'react'

export function ResourceState({ loading, error, empty, children, emptyTitle = 'Nothing here yet.', emptyDescription }: { loading: boolean; error?: string; empty: boolean; children: ReactNode; emptyTitle?: string; emptyDescription?: string }) {
  if (loading) return <Center py={80}><Loader color="dark" /></Center>
  if (error) return <Alert color="red" title="Could not load this resource">{error}</Alert>
  if (empty) return <Center py={80}><Stack align="center" gap={4}><Text fw={600}>{emptyTitle}</Text>{emptyDescription ? <Text c="dimmed" ta="center">{emptyDescription}</Text> : null}</Stack></Center>
  return <>{children}</>
}
