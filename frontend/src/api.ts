import type {
  LoginRequest, LoginResponse, User, Session,
  Project, CreateProjectRequest, Group, AuditLog, AuthMetrics,
} from './types'

const BASE = '/api'

class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message)
  }
}

async function request<T>(url: string, opts: RequestInit = {}): Promise<T> {
  const token = localStorage.getItem('access_token')
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(opts.headers as Record<string, string>),
  }
  if (token) headers['Authorization'] = `Bearer ${token}`

  const res = await fetch(BASE + url, { ...opts, headers })
  if (res.status === 401) {
    const refreshed = await tryRefresh()
    if (refreshed) {
      headers['Authorization'] = `Bearer ${localStorage.getItem('access_token')}`
      const retry = await fetch(BASE + url, { ...opts, headers })
      if (!retry.ok) throw new ApiError(retry.status, (await retry.json()).error)
      return retry.json()
    }
    localStorage.clear()
    window.location.href = '/login'
    throw new ApiError(401, 'unauthorized')
  }
  if (!res.ok) throw new ApiError(res.status, (await res.json()).error || res.statusText)
  if (res.status === 204) return undefined as T
  return res.json()
}

async function tryRefresh(): Promise<boolean> {
  const refresh = localStorage.getItem('refresh_token')
  if (!refresh) return false
  try {
    const res = await fetch(BASE + '/auth/refresh', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: refresh }),
    })
    if (!res.ok) return false
    const data: LoginResponse = await res.json()
    localStorage.setItem('access_token', data.access_token)
    localStorage.setItem('refresh_token', data.refresh_token)
    localStorage.setItem('user', JSON.stringify(data.user))
    return true
  } catch {
    return false
  }
}

export const api = {
  // Auth
  login: (data: LoginRequest) =>
    request<LoginResponse>('/auth/login', { method: 'POST', body: JSON.stringify(data) }),

  logout: () =>
    request<void>('/auth/logout', { method: 'POST' }),

  refresh: () =>
    request<LoginResponse>('/auth/refresh', { method: 'POST', body: JSON.stringify({ refresh_token: localStorage.getItem('refresh_token') }) }),

  changePassword: (oldPassword: string, newPassword: string) =>
    request<void>('/auth/change-password', {
      method: 'POST',
      body: JSON.stringify({ old_password: oldPassword, new_password: newPassword }),
    }),

  // Sessions
  getSessions: () =>
    request<Session[]>('/auth/sessions'),

  revokeSession: (id: string) =>
    request<void>(`/auth/sessions/${id}`, { method: 'DELETE' }),

  // Admin: Users
  listUsers: (role?: string) =>
    request<User[]>(`/auth/admin/users${role ? `?role=${role}` : ''}`),

  createUser: (data: { username: string; email: string; password?: string; role: string; group_id?: number }) =>
    request<User>('/auth/admin/users', { method: 'POST', body: JSON.stringify(data) }),

  resetPassword: (userId: string) =>
    request<{ temp_password: string }>(`/auth/admin/users/${userId}/reset-password`, { method: 'POST' }),

  lockUser: (userId: string) =>
    request<void>(`/auth/admin/users/${userId}/lock`, { method: 'POST' }),

  unlockUser: (userId: string) =>
    request<void>(`/auth/admin/users/${userId}/unlock`, { method: 'POST' }),

  // Admin: Groups
  listGroups: () =>
    request<Group[]>('/auth/admin/groups'),

  createGroup: (name: string, teacherId?: string) =>
    request<Group>('/auth/admin/groups', { method: 'POST', body: JSON.stringify({ name, teacher_id: teacherId }) }),

  // Admin: Audit
  getAuditLogs: () =>
    request<AuditLog[]>('/auth/super-admin/audit-logs'),

  // Admin: Metrics
  getAuthMetrics: () =>
    request<AuthMetrics>('/auth/admin/metrics/auth'),

  // Projects
  listProjects: () =>
    request<Project[]>('/projects'),

  createProject: (data: CreateProjectRequest) =>
    request<Project>('/projects', { method: 'POST', body: JSON.stringify(data) }),

  getProject: (id: string) =>
    request<Project>(`/projects/${id}`),

  deleteProject: (id: string) =>
    request<void>(`/projects/${id}`, { method: 'DELETE' }),

  startProject: (id: string) =>
    request<Project>(`/projects/${id}/start`, { method: 'POST' }),

  stopProject: (id: string) =>
    request<Project>(`/projects/${id}/stop`, { method: 'POST' }),
}
