import { Alert, Anchor, Badge, Button, Group, Loader, Stack, Table, Text } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconPlus, IconUserShield } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useDeleteRole, useRoles } from '../../api/roles'
import type { Role } from '../../api/types'
import { ConfirmButton } from '../../components/ConfirmButton'
import { PageHeader } from '../../components/PageHeader'
import { errorText } from '../../lib/errors'
import { roleName } from '../../lib/permissions'

/**
 * The community's roles: the Administrator first, then Residents (every resident holds it; only its permissions
 * change), then the roles admins made, each with how many people hold it.
 */
export function RolesPage() {
  const { t } = useTranslation()
  const roles = useRoles()
  const del = useDeleteRole()
  const remove = (r: Role) =>
    del.mutate(r.id, {
      onSuccess: () => notifications.show({ message: t('common.saved'), color: 'green' }),
      onError: (err) => notifications.show({ message: errorText(t, err), color: 'red' }),
    })
  return (
    <Stack>
      <PageHeader icon={IconUserShield} title={t('admin.roles.title')} description={t('admin.roles.description')}
        actions={<Button component={Link} to="/admin/roles/new" leftSection={<IconPlus size={16} />}>{t('admin.roles.add')}</Button>} />
      {roles.isPending ? (
        <Loader />
      ) : roles.isError ? (
        <Alert color="red">{errorText(t, roles.error)}</Alert>
      ) : (
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t('admin.roles.name')}</Table.Th>
              <Table.Th>{t('admin.roles.holders')}</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {roles.data.map((r) => (
              <Table.Tr key={r.id}>
                <Table.Td>
                  <Anchor component={Link} to={`/admin/roles/${r.id}`} fw={500}>{roleName(t, r)}</Anchor>
                  {/* The system roles are stored with their English texts: described in the viewer's language. */}
                  <Text size="xs" c="dimmed">
                    {r.automatic ? t('admin.roles.residents.description') : r.system ? t('admin.roles.system') : r.description}
                  </Text>
                </Table.Td>
                <Table.Td>
                  <Badge variant="light" color={r.holders > 0 ? 'blue' : 'gray'} radius="sm">{r.holders}</Badge>
                </Table.Td>
                <Table.Td>
                  {(!r.system || r.automatic) && (
                    <Group gap={4} justify="flex-end" wrap="nowrap">
                      <Button size="xs" variant="subtle" component={Link} to={`/admin/roles/${r.id}`}>{t('common.edit')}</Button>
                      {!r.system && <ConfirmButton size="xs" variant="subtle" color="red" loading={del.isPending && del.variables === r.id}
                        message={t('admin.roles.deleteConfirm', { name: r.name, count: r.holders })} onConfirm={() => remove(r)}>
                        {t('common.delete')}
                      </ConfirmButton>}
                    </Group>
                  )}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
    </Stack>
  )
}
