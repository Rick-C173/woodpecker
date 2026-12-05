// @vitest-environment jsdom
/** model_selection 开关：关闭时不请求模型目录，选择态必须为空。 */

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useChatModelSelection } from './use-chat-models';

const { getMock } = vi.hoisted(() => ({ getMock: vi.fn() }));

vi.mock('@/api/client', () => ({
  api: { GET: (...args: unknown[]) => getMock(...args) },
}));

function wrapper({ children }: { children: ReactNode }) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
}

describe('useChatModelSelection', () => {
  beforeEach(() => {
    getMock.mockReset();
    localStorage.clear();
  });

  it('开关关闭时不拉取目录且 selected 为 null', async () => {
    getMock.mockResolvedValue({ data: { flags: { model_selection: false } }, response: new Response() });
    const { result } = renderHook(() => useChatModelSelection(), { wrapper });

    await waitFor(() => expect(result.current.selectionEnabled).toBe(false));
    expect(result.current.selectedId).toBeNull();
    expect(result.current.selected).toBeNull();
    expect(getMock).toHaveBeenCalledWith('/api/v1/features', {});
    expect(getMock).not.toHaveBeenCalledWith('/api/v1/chat-models', expect.anything());
  });

  it('开关开启时读取目录并选择默认模型', async () => {
    getMock.mockImplementation(async (path: string) => {
      if (path === '/api/v1/features') {
        return { data: { flags: { model_selection: true } }, response: new Response() };
      }
      if (path === '/api/v1/chat-models') {
        return {
          data: { system: [{ id: 7, model_name: 'default', is_default: true }], mine: [] },
          response: new Response(),
        };
      }
      throw new Error('unexpected path: ' + path);
    });
    const { result } = renderHook(() => useChatModelSelection(), { wrapper });

    await waitFor(() => expect(result.current.selectedId).toBe(7));
    expect(result.current.selectionEnabled).toBe(true);
    expect(result.current.selected?.id).toBe(7);
  });
});
