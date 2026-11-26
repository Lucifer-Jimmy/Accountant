import { NavLink, Outlet, useLocation } from "react-router"
import {
  ChartLine,
  ClipboardPenLine,
  Layers,
  LineChart,
  PanelLeftIcon,
  Settings2,
  Target,
  Wallet,
} from "lucide-react"

import { useLedgerChanged } from "@/hooks/use-ledger-changed"
import { useSidebar } from "@/hooks/use-sidebar"
import { useThemeSetting } from "@/hooks/use-theme-setting"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
} from "@/components/ui/sidebar"

/** Navigation entries, one per route. */
const NAVIGATION = [
  { to: "/", label: "总览", icon: Wallet },
  { to: "/monthly", label: "月度记录", icon: ClipboardPenLine },
  { to: "/trends", label: "趋势", icon: ChartLine },
  { to: "/allocation", label: "资产配置", icon: Target },
  { to: "/investment", label: "投资记账", icon: LineChart },
  { to: "/accounts", label: "账户", icon: Layers },
  { to: "/settings", label: "设置", icon: Settings2 },
]

/**
 * App is the shell: sidebar navigation and the page area. It applies the stored
 * theme, which the settings page chooses.
 */
export function App() {
  useLedgerChanged()
  useThemeSetting()
  const { pathname } = useLocation()

  return (
    <SidebarProvider>
      <AppSidebar pathname={pathname} />
      <SidebarInset className="h-svh min-h-0 overflow-hidden">
        <div className="min-h-0 flex-1 overflow-y-auto">
          <div className="mx-auto max-w-6xl px-7 py-6">
            <Outlet />
          </div>
        </div>
      </SidebarInset>
    </SidebarProvider>
  )
}

/** AppSidebar is the navigation column: the brand, the seven routes and the toggle at its foot. */
function AppSidebar({ pathname }: { pathname: string }) {
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" asChild tooltip="个人财务">
              <NavLink to="/">
                <div className="bg-sidebar-primary text-sidebar-primary-foreground flex aspect-square size-8 items-center justify-center rounded-lg">
                  <Wallet className="size-4" />
                </div>
                <div className="grid flex-1 text-left text-sm leading-tight">
                  <span className="truncate font-semibold">个人财务</span>
                  <span className="text-muted-foreground truncate text-xs">月末余额记账</span>
                </div>
              </NavLink>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              {NAVIGATION.map((item) => (
                <SidebarMenuItem key={item.to}>
                  <SidebarMenuButton
                    asChild
                    isActive={isActive(pathname, item.to)}
                    tooltip={item.label}
                  >
                    <NavLink to={item.to}>
                      <item.icon />
                      <span>{item.label}</span>
                    </NavLink>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarFooter>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarToggle />
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}

/**
 * SidebarToggle collapses and expands the sidebar from its foot, muted because
 * it arranges the window rather than going anywhere. Its icon keeps its place in
 * both states, so a second click undoes the first without moving the pointer.
 */
function SidebarToggle() {
  const { state, toggleSidebar } = useSidebar()
  const expanded = state === "expanded"
  return (
    <SidebarMenuButton
      onClick={toggleSidebar}
      tooltip="展开侧栏（Ctrl + B）"
      aria-expanded={expanded}
      aria-keyshortcuts="Control+B"
      className="text-muted-foreground"
    >
      <PanelLeftIcon />
      <span>{expanded ? "收起侧栏" : "展开侧栏"}</span>
      <span className="ml-auto text-xs tabular-nums group-data-[collapsible=icon]:hidden">
        Ctrl+B
      </span>
    </SidebarMenuButton>
  )
}

/** isActive mirrors NavLink's own matching: "/" is exact, the rest are prefixes. */
function isActive(pathname: string, to: string): boolean {
  if (to === "/") {
    return pathname === "/"
  }
  return pathname === to || pathname.startsWith(`${to}/`)
}
