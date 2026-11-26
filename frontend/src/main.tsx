import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { RouterProvider } from "react-router"
import dayjs from "dayjs"
import "dayjs/locale/zh-cn"

import { router } from "@/app/router"
import { EditContextMenu } from "@/components/edit-context-menu"
import { Toaster } from "@/components/ui/sonner"
import { installDesktopGuards } from "@/lib/desktop"
import "@/index.css"

// The whole interface is in Simplified Chinese.
dayjs.locale("zh-cn")

// The window should behave like a desktop program, not a web page.
installDesktopGuards()

// Every Go call runs through a query or a mutation, which ledger:changed
// invalidates. Go calls are local, so they must not wait for the network:
// TanStack Query would otherwise pause them after the window's "offline" event.
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      networkMode: "always",
      retry: false,
      refetchOnWindowFocus: false,
      staleTime: 30_000,
    },
    mutations: {
      networkMode: "always",
    },
  },
})

const root = document.getElementById("root")
if (!root) {
  throw new Error("index.html 缺少 #root")
}

createRoot(root).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
      <Toaster position="top-center" richColors />
      <EditContextMenu />
    </QueryClientProvider>
  </StrictMode>,
)
