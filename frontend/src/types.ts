export interface User {
  id: string
  username: string
  email: string
  role: 'super_admin' | 'admin' | 'teacher' | 'student' | 'auditor'
  group_id: number | null
  is_active: boolean
  is_locked: boolean
  created_at: string
}

export interface LoginRequest {
  username: string
  password: string
}

export interface LoginResponse {
  access_token: string
  refresh_token: string
  expires_in: number
  user: User
}

export interface Session {
  id: string
  user_agent: string
  ip_address: string
  created_at: string
  expires_at: string
  is_active: boolean
}

export interface Project {
  id: string
  user_id: string
  name: string
  description: string
  status: 'creating' | 'running' | 'stopped' | 'error'
  port: number | null
  created_at: string
  updated_at: string
}

export interface CreateProjectRequest {
  name: string
  description?: string
}

export interface Group {
  id: string
  name: string
  teacher_id: string | null
  max_students: number
  quota_disk_gb: number
  quota_max_projects: number
  created_at: string
}

export interface AuditLog {
  id: string
  user_id: string | null
  action: string
  details: Record<string, unknown>
  ip_address: string
  user_agent: string
  created_at: string
}

export interface AuthMetrics {
  total_users: number
  locked_accounts: number
  active_sessions: number | Record<string, number>
}
