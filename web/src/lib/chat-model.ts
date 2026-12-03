/**
 * 对话模型选择的本地持久化（一期）：记住用户上次选择的模型条目 ID。
 * 空值 = 使用系统默认；服务端不可用时静默回退。
 */

const KEY = 'wp-chat-model-entry';

export function getSelectedChatModelId(): number | null {
  try {
    const raw = localStorage.getItem(KEY);
    if (!raw) return null;
    const id = Number(raw);
    return Number.isFinite(id) && id > 0 ? id : null;
  } catch {
    return null;
  }
}

export function setSelectedChatModelId(id: number | null): void {
  try {
    if (id === null) localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, String(id));
  } catch {
    /* 隐私模式静默失败 */
  }
}
