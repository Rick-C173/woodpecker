/**
 * 站内通知（P3）：列表 + 未读数，30s 轮询；单条/全部已读。
 */

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '@/api/client';
import type { components } from '@/api/schema';

type NotificationItem = components['schemas']['service.NotificationItem'];

export interface NotificationListData {
  items: NotificationItem[];
  unread_count: number;
}

const EMPTY: NotificationListData = { items: [], unread_count: 0 };

export function useNotifications(enabled = true) {
  return useQuery({
    queryKey: ['notifications'],
    queryFn: async (): Promise<NotificationListData> => {
      const { data, response } = await api.GET('/api/v1/notifications', {
        params: { query: { limit: 20 } },
      });
      if (!response.ok || !data) return EMPTY;
      return {
        items: data.items ?? [],
        unread_count: data.unread_count ?? 0,
      };
    },
    staleTime: 15_000,
    refetchInterval: 30_000,
    enabled,
  });
}

export function useMarkNotificationRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: number): Promise<void> => {
      const { response } = await api.POST('/api/v1/notifications/{id}/read', {
        params: { path: { id } },
      });
      if (!response.ok) throw new Error('标记已读失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}

export function useMarkAllNotificationsRead() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (): Promise<void> => {
      const { response } = await api.POST('/api/v1/notifications/read-all', {});
      if (!response.ok) throw new Error('标记全部已读失败');
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['notifications'] });
    },
  });
}
