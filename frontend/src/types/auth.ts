export interface User {
  id: string;
  username: string;
  email: string;
  role: 'super_admin' | 'admin' | 'teacher' | 'student' | 'auditor';
  group_id: number | null;
  is_active: boolean;
  is_locked: boolean;
  created_at: string;
}

export interface LoginResponse {
  access_token: string;
  refresh_token: string;
  expires_in: number;
  user: User;
}

export interface Session {
  id: string;
  user_agent: string;
  ip_address: string;
  created_at: string;
  expires_at: string;
  is_active: boolean;
}

export interface AuthState {
  user: User | null;
  accessToken: string | null;
  refreshToken: string | null;
  isAuthenticated: boolean;
  isLoading: boolean;
}
