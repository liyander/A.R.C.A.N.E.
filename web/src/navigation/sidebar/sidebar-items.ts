import {
  Activity,
  Ban,
  BellRing,
  Bot,
  Brain,
  Bug,
  ClipboardList,
  FileCode2,
  FolderOpen,
  FolderSync,
  LayoutDashboard,
  type LucideIcon,
  MessageSquare,
  Network,
  Plug,
  Radio,
  ScrollText,
  Settings2,
  ShieldAlert,
  Sparkles,
  Target,
  Terminal,
  Wrench,
} from "lucide-react";

export type NavBadge = "new" | "soon";

export interface NavSubItem {
  id: string;
  title: string;
  url: string;
  icon?: LucideIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

interface NavItemBase {
  id: string;
  title: string;
  icon?: LucideIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

export interface NavMainLinkItem extends NavItemBase {
  url: string;
  subItems?: never;
}

export interface NavMainParentItem extends NavItemBase {
  subItems: NavSubItem[];
}

export type NavMainItem = NavMainLinkItem | NavMainParentItem;

export interface NavGroup {
  id: number;
  label?: string;
  items: NavMainItem[];
}

export const sidebarItems: NavGroup[] = [
  {
    id: 1,
    label: "Workspace",
    items: [
      { id: "dashboard", title: "Overview", url: "/dashboard", icon: LayoutDashboard },
      { id: "tasks", title: "Tasks", url: "/function/tasks", icon: Target },
      { id: "findings", title: "Findings", url: "/function/findings", icon: Bug },
      { id: "assets", title: "Assets", url: "/function/assets", icon: Network },
      { id: "sast", title: "Code security", url: "/function/sast", icon: FileCode2 },
      { id: "workspace", title: "Workspace files", url: "/function/workspace", icon: FolderOpen },
      { id: "chat", title: "Chat", url: "/chat", icon: MessageSquare },
    ],
  },
  {
    id: 2,
    label: "Activity",
    items: [
      { id: "approvals", title: "Approvals", url: "/system/intercept/approvals", icon: ClipboardList },
      { id: "traffic", title: "Traffic", url: "/function/traffic", icon: Activity },
      { id: "commands", title: "Tool runs", url: "/function/commands", icon: Terminal },
      { id: "llm-records", title: "LLM recordings", url: "/function/llm-records", icon: Radio },
      { id: "logs", title: "System logs", url: "/system/logs", icon: ScrollText },
    ],
  },
  {
    id: 3,
    label: "Settings",
    items: [
      { id: "settings", title: "System settings", url: "/system/settings", icon: Settings2 },
      { id: "llm", title: "Model profiles", url: "/system/llm", icon: Brain },
      { id: "agents", title: "Agents", url: "/system/agents", icon: Bot },
      { id: "mcp", title: "MCP servers", url: "/system/mcp", icon: Plug },
      { id: "skills", title: "Skills", url: "/system/skills", icon: Sparkles },
      { id: "tools", title: "Tools", url: "/system/tools", icon: Wrench },
      { id: "notify", title: "Notifications", url: "/system/notify", icon: BellRing },
      { id: "intercept", title: "Command intercept", url: "/system/intercept", icon: ShieldAlert },
      { id: "asset-intercept", title: "Asset blocking", url: "/system/intercept/assets", icon: Ban },
      { id: "sync", title: "Asset sync", url: "/function/sync", icon: FolderSync },
    ],
  },
];

export function getActiveNavLink(pathname: string, groups: readonly NavGroup[] = sidebarItems) {
  let path = pathname.replace(/\/+$/, "");
  try {
    path = decodeURIComponent(path);
  } catch {
    // Use the literal pathname when it contains an incomplete escape.
  }

  let match: { url: string; title: string; group?: string } | undefined;
  for (const { label, items } of groups) {
    for (const item of items) {
      for (const link of item.subItems ?? [item]) {
        if ((path === link.url || path.startsWith(`${link.url}/`)) && link.url.length > (match?.url.length ?? 0)) {
          match = { url: link.url, title: link.title, group: label };
        }
      }
    }
  }
  return match;
}
