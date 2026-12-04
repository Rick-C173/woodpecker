/**
 * 知识库内置图标库：key 与后端 service.KBIconKeys 白名单保持一致。
 * 前端按 key 渲染 lucide 图标，不请求图片接口。
 */

import {
  BookOpen,
  Bot,
  Briefcase,
  Code2,
  Database,
  FileText,
  FlaskConical,
  Globe2,
  GraduationCap,
  Layers,
  Shield,
  Zap,
  type LucideIcon,
} from 'lucide-react';

export interface KbIconOption {
  key: string;
  label: string;
  icon: LucideIcon;
}

export const KB_ICON_OPTIONS: readonly KbIconOption[] = [
  { key: 'book-open', label: '文档', icon: BookOpen },
  { key: 'database', label: '数据库', icon: Database },
  { key: 'code', label: '代码', icon: Code2 },
  { key: 'globe', label: '网页', icon: Globe2 },
  { key: 'shield', label: '安全', icon: Shield },
  { key: 'bot', label: '智能', icon: Bot },
  { key: 'flask', label: '实验', icon: FlaskConical },
  { key: 'briefcase', label: '业务', icon: Briefcase },
  { key: 'graduation-cap', label: '学习', icon: GraduationCap },
  { key: 'layers', label: '分层', icon: Layers },
  { key: 'zap', label: '效率', icon: Zap },
  { key: 'file-text', label: '文本', icon: FileText },
];

/** 内置图标可选颜色（与图标底色弱化搭配）。 */
export const KB_ICON_COLORS: readonly string[] = [
  '#2563eb',
  '#7c3aed',
  '#0891b2',
  '#059669',
  '#d97706',
  '#dc2626',
];

export function kbIconByKey(key?: string | null): LucideIcon | null {
  if (!key) return null;
  return KB_ICON_OPTIONS.find((o) => o.key === key)?.icon ?? null;
}
