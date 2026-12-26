import { computed, shallowRef } from 'vue'

export const roles = { admin: '管理员', operator: '操作员', viewer: '只读用户' }
export type Role = keyof typeof roles
export interface Member { id: string; username: string; role: Role }
export const currentMember = shallowRef<Member>()
export const isAdmin = computed(() => currentMember.value?.role === 'admin')
export const canEdit = computed(() => isAdmin.value || currentMember.value?.role === 'operator')

export function canVisit(path: string) {
  if (isAdmin.value) return true
  if (['/tasks', '/history', '/settings'].includes(path)) return true
  return canEdit.value && ['/editor', '/environments', '/tags'].includes(path)
}
