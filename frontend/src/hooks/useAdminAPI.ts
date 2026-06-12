import { useCallback } from 'react';
import { useAuth } from './useAuth';
import type { User, Session } from '../types/auth';

const ADMIN_API = '/api/auth/admin';

export function useAdminAPI() {
  const { accessToken } = useAuth();

  const adminRequest = useCallback(async (path: string, options: RequestInit = {}) => {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...(options.headers as Record<string, string>),
    };
    if (accessToken) {
      headers['Authorization'] = `Bearer ${accessToken}`;
    }

    const response = await fetch(`${ADMIN_API}${path}`, { ...options, headers });
    return response.json();
  }, [accessToken]);

  const listUsers = useCallback(async (role?: string): Promise<User[]> => {
    const query = role ? `?role=${role}` : '';
    return adminRequest(`/users${query}`);
  }, [adminRequest]);

  const createUser = useCallback(async (data: {
    username: string;
    email: string;
    role: string;
    group_id?: number | null;
  }): Promise<User & { temp_password?: string }> => {
    return adminRequest('/users', {
      method: 'POST',
      body: JSON.stringify(data),
    });
  }, [adminRequest]);

  const resetPassword = useCallback(async (userId: string): Promise<{ temp_password: string }> => {
    return adminRequest(`/users/${userId}/reset-password`, { method: 'POST' });
  }, [adminRequest]);

  const lockUser = useCallback(async (userId: string) => {
    return adminRequest(`/users/${userId}/lock`, { method: 'POST' });
  }, [adminRequest]);

  const unlockUser = useCallback(async (userId: string) => {
    return adminRequest(`/users/${userId}/unlock`, { method: 'POST' });
  }, [adminRequest]);

  const getGroups = useCallback(async () => {
    return adminRequest('/groups');
  }, [adminRequest]);

  const createGroup = useCallback(async (name: string, teacherId?: string) => {
    return adminRequest('/groups', {
      method: 'POST',
      body: JSON.stringify({ name, teacher_id: teacherId }),
    });
  }, [adminRequest]);

  const getAuthMetrics = useCallback(async () => {
    return adminRequest('/metrics/auth');
  }, [adminRequest]);

  return {
    listUsers,
    createUser,
    resetPassword,
    lockUser,
    unlockUser,
    getGroups,
    createGroup,
    getAuthMetrics,
  };
}
