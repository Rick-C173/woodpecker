// @vitest-environment jsdom
/** 注册页：无邀请参数时只受 self_register 开关控制；邀请链接不受该开关影响。 */

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RegisterPage } from './register';

const { getMock } = vi.hoisted(() => ({ getMock: vi.fn() }));

vi.mock('@/api/client', () => ({
  api: {
    GET: (...args: unknown[]) => getMock(...args),
    POST: vi.fn(),
  },
}));

vi.mock('@/lib/auth', () => ({
  setAuth: vi.fn(),
  adminRoleOf: () => 0,
}));

vi.mock('@/components/theme/theme-controls', () => ({
  ThemeToggleButton: () => <button type="button">theme</button>,
}));

function renderRegister(entry = '/register') {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[entry]}>
        <Routes>
          <Route path="/register" element={<RegisterPage />} />
          <Route path="/login" element={<div>登录页</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('RegisterPage self-register feature flag', () => {
  beforeEach(() => {
    getMock.mockReset();
  });

  it('开关关闭时不渲染自助注册表单', async () => {
    getMock.mockResolvedValue({ data: { self_register: false }, response: new Response() });
    renderRegister();

    expect(await screen.findByText(/自助注册未开放/)).toBeInTheDocument();
    expect(screen.queryByTestId('self-register-form')).not.toBeInTheDocument();
  });

  it('开关开启时渲染自助注册表单', async () => {
    getMock.mockResolvedValue({ data: { self_register: true }, response: new Response() });
    renderRegister();

    expect(await screen.findByTestId('self-register-form')).toBeInTheDocument();
    expect(getMock).toHaveBeenCalledWith('/api/v1/auth/features', {});
  });

  it('邀请链接仍走邀请校验，不读取公开开关', async () => {
    getMock.mockResolvedValue({
      data: { email: 'invite@example.com', expires_at: '', username: '', display_name: '' },
      response: new Response(),
    });
    renderRegister('/register?invite=token-1');

    expect(await screen.findByText('完成注册')).toBeInTheDocument();
    expect(getMock).toHaveBeenCalledWith(
      '/api/v1/auth/invitations/{token}',
      expect.objectContaining({ params: { path: { token: 'token-1' } } }),
    );
    expect(getMock).not.toHaveBeenCalledWith('/api/v1/auth/features', expect.anything());
  });
});
