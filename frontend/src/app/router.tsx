import { createHashRouter } from "react-router"

import { App } from "@/app/app"
import { AccountDetailPage } from "@/pages/account-detail-page"
import { AccountsPage } from "@/pages/accounts-page"
import { AllocationPage } from "@/pages/allocation-page"
import { InvestmentPage } from "@/pages/investment-page"
import { TrendsPage } from "@/pages/trends-page"
import { MonthlyPage } from "@/pages/monthly-page"
import { OverviewPage } from "@/pages/overview-page"
import { SettingsPage } from "@/pages/settings-page"

/**
 * router is the app's route table, on hash history because the app is served
 * from files embedded in accountant.exe.
 */
export const router = createHashRouter([
  {
    path: "/",
    Component: App,
    children: [
      { index: true, Component: OverviewPage },
      { path: "monthly", Component: MonthlyPage },
      { path: "trends", Component: TrendsPage },
      { path: "allocation", Component: AllocationPage },
      { path: "investment", Component: InvestmentPage },
      { path: "accounts", Component: AccountsPage },
      { path: "accounts/:accountId", Component: AccountDetailPage },
      { path: "settings", Component: SettingsPage },
    ],
  },
])
