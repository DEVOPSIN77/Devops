import { useState, useCallback, useEffect } from 'react';
import type { User, LoginResponse, Session } from '../types/auth';

const API_BASE = '/api/auth';

export function useAuth() {
  const [user, setUser] = useState<User | null>(null);
  const [accessToken, setAccessToken] = useState<string | null>(
    localStorage.getItem('access_token')
  );
  const [refreshToken, setRefreshToken] = useState<string | null>(
    localStorage.getItem('refresh_token')
  );
  const [isLoading, setIsLoading] = useState(false);

  const isAuthenticated = !!accessToken && !!user;

  const apiRequest = useCallback(async (path: string, options: RequestInit = {}) => {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...(options.headers as Record<string, string>),
    };

    if (accessToken) {
      headers['Authorization'] = `Bearer ${accessToken}`;
    }

    const response = await fetch(`${API_BASE}${path}`, {
      ...options,
      headers,
    });

    if (response.status === 401 && refreshToken) {
      const refreshed = await refreshTokens();
      if (refreshed) {
        headers['Authorization'] = `Bearer ${accessToken}`;
        const retry = await fetch(`${API_BASE}${path}`, { ...options, headers });
        return retry.json();
      }
    }

    return response.json();
  }, [accessToken, refreshToken]);

  const refreshTokens = useCallback(async () => {
    if (!refreshToken) return false;

    try {
      const response = await fetch(`${API_BASE}/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: refreshToken }),
      });

      if (!response.ok) return false;

      const data: LoginResponse = await response.json();
      setAccessToken(data.access_token);
      setRefreshToken(data.refresh_token);
      setUser(data.user);
      localStorage.setItem('access_token', data.access_token);
      localStorage.setItem('refresh_token', data.refresh_token);
      return true;
    } catch {
      return false;
    }
  }, [refreshToken]);

  const login = useCallback(async (username: string, password: string) => {
    setIsLoading(true);
    try {
      const response = await fetch(`${API_BASE}/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password }),
      });

      if (!response.ok) {
        const err = await response.json();
        throw new Error(err.error || 'Login failed');
      }

      const data: LoginResponse = await response.json();
      setUser(data.user);
      setAccessToken(data.access_token);
      setRefreshToken(data.refresh_token);
      localStorage.setItem('access_token', data.access_token);
      localStorage.setItem('refresh_token', data.refresh_token);
    } finally {
      setIsLoading(false);
    }
  }, []);

  const logout = useCallback(async () => {
    await apiRequest('/logout', { method: 'POST' });
    setUser(null);
    setAccessToken(null);
    setRefreshToken(null);
    localStorage.removeItem('access_token');
    localStorage.removeItem('refresh_token');
  }, [apiRequest]);

  const changePassword = useCallback(async (oldPassword: string, newPassword: string) => {
    return apiRequest('/change-password', {
      method: 'POST',
      body: JSON.stringify({ old_password: oldPassword, new_password: newPassword }),
    });
  }, [apiRequest]);

  const getSessions = useCallback(async (): Promise<Session[]> => {
    return apiRequest('/sessions');
  }, [apiRequest]);

  const revokeSession = useCallback(async (sessionId: string) => {
    return apiRequest(`/sessions/${sessionId}`, { method: 'DELETE' });
  }, [apiRequest]);

  useEffect(() => {
    const token = localStorage.getItem('access_token');
    if (token) {
      refreshTokens();
    }
  }, []);

  return {
    user,
    accessToken,
    isAuthenticated,
    isLoading,
    login,
    logout,
    changePassword,
    getSessions,
    revokeSession,
    refreshTokens,
  };
}
