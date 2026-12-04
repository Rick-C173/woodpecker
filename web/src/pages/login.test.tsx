// @vitest-environment jsdom
/** 登录页首次引导契约：只有 web_setup_available=true 才进入 /setup，不渲染旧注册管理员表单。 */

import { render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { LoginPage } from './login';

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

function renderLogin() {
  return render(
    <MemoryRouter initialEntries={['/login']}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/setup" element={<div data-testid="setup-page">初始化页</div>} />
        <Route path="*" element={<LoginPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('LoginPage bootstrap entry', () => {
  beforeEach(() => {
    getMock.mockReset();
    getMock.mockImplementation(async (path: string) => {
      if (path === '/api/v1/setup/status') {
        return { data: { web_setup_available: false }, response: new Response() };
      }
      if (path === '/api/v1/auth/oidc/status') {
        return { data: { enabled: false }, response: new Response() };
      }
      throw new Error('unexpected path: ' + path);
    });
  });

  it('普通 env/disabled 模式不显示“初始化管理员”，也不调用旧 bootstrap 接口', async () => {
    render(
      <MemoryRouter initialEntries={['/login']}>
        <LoginPage />
      </MemoryRouter>,
    );

    await waitFor(() => {
      expect(getMock).toHaveBeenCalledWith('/api/v1/setup/status', {});
    });
    expect(screen.queryByTestId('setup-link')).not.toBeInTheDocument();
    expect(screen.queryByTestId('bootstrap-form')).not.toBeInTheDocument();
    expect(getMock).not.toHaveBeenCalledWith('/api/v1/auth/bootstrap', expect.anything());
  });

  it('Web 引导可用时自动跳转 /setup', async () => {
    getMock.mockImplementation(async (path: string) => {
      if (path === '/api/v1/setup/status') {
        return { data: { web_setup_available: true }, response: new Response() };
      }
      return { data: { enabled: false }, response: new Response() };
    });

    renderLogin();

    expect(await screen.findByTestId('setup-page')).toBeInTheDocument();
    expect(screen.queryByTestId('login-page')).not.toBeInTheDocument();
  });
});
