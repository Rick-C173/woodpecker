/**
 * uiStore：纯 UI 态（架构 §1.7）。任何服务端数据不进此 store。
 * 主题偏好不在此处（由 ThemeProvider/PaletteProvider 以 wp-theme/wp-palette 键持久化）。
 */

import { create } from 'zustand';

interface UiState {
  /** 知识库侧栏折叠（桌面 ≥lg；1024–1279 默认折叠，见初始值） */
  sidebarCollapsed: boolean;
  toggleSidebar: () => void;
  /** 移动端导航抽屉（<lg 屏侧栏为 off-canvas） */
  mobileNavOpen: boolean;
  setMobileNavOpen: (open: boolean) => void;
  /** 命令面板（Ctrl+K）开关 */
  commandOpen: boolean;
  setCommandOpen: (open: boolean) => void;
  toggleCommand: () => void;
  /** 引用抽屉开关（聊天窗内） */
  citationsDrawerOpen: boolean;
  /** 抽屉当前聚焦的引用 seq（点击行内 [n] / 引用 chip 联动滚动） */
  citationsSeq: number | null;
  /** 打开抽屉并聚焦某条引用 */
  openCitation: (seq: number) => void;
  closeCitationsDrawer: () => void;
}

export const useUiStore = create<UiState>((set) => ({
  // 1024–1279 视口默认折叠为图标栏（评审 P0-1 断点策略）；≥1280 展开
  sidebarCollapsed: typeof window !== 'undefined' && window.innerWidth < 1280,
  toggleSidebar: () => set((s) => ({ sidebarCollapsed: !s.sidebarCollapsed })),

  mobileNavOpen: false,
  setMobileNavOpen: (open) => set({ mobileNavOpen: open }),

  commandOpen: false,
  setCommandOpen: (open) => set({ commandOpen: open }),
  toggleCommand: () => set((s) => ({ commandOpen: !s.commandOpen })),

  citationsDrawerOpen: false,
  citationsSeq: null,
  openCitation: (seq) => set({ citationsDrawerOpen: true, citationsSeq: seq }),
  closeCitationsDrawer: () => set({ citationsDrawerOpen: false, citationsSeq: null }),
}));
