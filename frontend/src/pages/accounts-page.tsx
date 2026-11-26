import { useState } from "react"
import { Link } from "react-router"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { Plus, Trash2 } from "lucide-react"

import {
  Service as LedgerService,
  type Account,
  type AccountInput,
} from "@bindings/accountant/internal/ledger"
import { AccountDialog } from "@/components/account-dialog"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { MonthPicker } from "@/components/month-picker"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"
import { EmptyState, PageDescription, PageHeader, PageTitle } from "@/components/page-header"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { emptyAccountInput, inputOf } from "@/lib/account-input"
import { currentPeriod } from "@/lib/dates"
import { errorMessage } from "@/lib/errors"
import { accountTypeLabel } from "@/lib/labels"
import { formatPeriod } from "@/lib/money"
import { displayAccountNo } from "@/lib/mask"

/**
 * AccountsPage lists every account and edits them in a dialog, so the list never
 * jumps and the user keeps their place.
 */
export function AccountsPage() {
  const queryClient = useQueryClient()
  const accounts = useQuery({
    queryKey: ["accounts"],
    queryFn: () => LedgerService.ListAccounts(),
  })
  const [editing, setEditing] = useState<AccountInput | null>(null)
  const [closing, setClosing] = useState<Account | null>(null)
  const [closePeriod, setClosePeriod] = useState(currentPeriod())
  const [removing, setRemoving] = useState<Account | null>(null)

  const save = useMutation({
    mutationFn: (input: AccountInput) =>
      input.id ? LedgerService.UpdateAccount(input) : LedgerService.CreateAccount(input),
    onSuccess: (_result, input) => {
      toast.success(input.id ? "账户已更新" : `已添加「${input.name}」`)
      setEditing(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const closeAccount = useMutation({
    mutationFn: ({ id, period }: { id: number; period: string }) =>
      LedgerService.CloseAccount(id, period),
    onSuccess: () => {
      toast.success("账户已停用，之后的月份不再出现")
      setClosing(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const remove = useMutation({
    mutationFn: (account: Account) => LedgerService.DeleteAccount(account.id),
    onSuccess: () => {
      toast.success("账户已删除")
      setRemoving(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const list = accounts.data ?? []
  const active = list.filter((account) => !account.endPeriod)
  const closed = list.filter((account) => account.endPeriod)

  return (
    <div>
      <PageHeader>
        <div>
          <PageTitle>账户</PageTitle>
          <PageDescription>每个账户建一条，每月只更新余额</PageDescription>
        </div>
        <Button onClick={() => setEditing(emptyAccountInput())}>
          <Plus /> 添加账户
        </Button>
      </PageHeader>

      {accounts.isLoading ? <Skeleton className="h-32 w-full" /> : null}
      {accounts.isError ? (
        <p className="text-destructive text-sm">{errorMessage(accounts.error)}</p>
      ) : null}

      <Card>
        <CardHeader>
          <CardTitle>正在使用</CardTitle>
          {/* The empty state below says it when there is none. */}
          {active.length > 0 ? <CardDescription>共 {active.length} 个账户</CardDescription> : null}
        </CardHeader>
        <CardContent>
          {accounts.isSuccess && active.length === 0 ? (
            <EmptyState
              title="先添加一个账户"
              description="从最常用的银行卡开始，可以之后再补。有了账户，月度记录页才知道要你填哪些余额。"
              action={
                <Button className="mt-2" onClick={() => setEditing(emptyAccountInput())}>
                  <Plus /> 添加账户
                </Button>
              }
            />
          ) : (
            <AccountTable
              accounts={active}
              onEdit={(account) => setEditing(inputOf(account))}
              onClose={(account) => {
                setClosePeriod(currentPeriod())
                setClosing(account)
              }}
              onRemove={setRemoving}
            />
          )}
        </CardContent>
      </Card>

      {closed.length > 0 ? (
        <Card className="mt-4">
          <CardHeader>
            <CardTitle>已停用</CardTitle>
            <CardDescription>停用的账户保留全部历史，只是不再出现在新的月份里</CardDescription>
          </CardHeader>
          <CardContent>
            <AccountTable accounts={closed} onEdit={(account) => setEditing(inputOf(account))} />
          </CardContent>
        </Card>
      ) : null}

      <AccountDialog
        draft={editing}
        saving={save.isPending}
        onClose={() => setEditing(null)}
        onSave={(input) => save.mutate(input)}
      />

      <ConfirmDialog
        open={closing !== null}
        title={`停用「${closing?.name ?? ""}」？`}
        description="停用后它不再出现在之后的月份里，已记录的月份保持不变。"
        confirmLabel="停用账户"
        busy={closeAccount.isPending}
        onCancel={() => setClosing(null)}
        onConfirm={() => {
          if (closing) {
            closeAccount.mutate({ id: closing.id, period: closePeriod })
          }
        }}
      >
        <Field>
          <FieldLabel>最后一个月</FieldLabel>
          <MonthPicker value={closePeriod} onChange={setClosePeriod} />
          <FieldDescription>
            这个月的余额要先记成 0：把钱转走后，到「月度记录」填 0。
          </FieldDescription>
        </Field>
      </ConfirmDialog>

      <ConfirmDialog
        open={removing !== null}
        title={`删除「${removing?.name ?? ""}」？`}
        description="只有还没记过余额的账户能删除（比如建错了）；记过余额的请用「停用」，历史会保留。删除后无法恢复。"
        confirmLabel="删除"
        destructive
        busy={remove.isPending}
        onCancel={() => setRemoving(null)}
        onConfirm={() => {
          if (removing) {
            remove.mutate(removing)
          }
        }}
      />
    </div>
  )
}

function AccountTable({
  accounts,
  onEdit,
  onClose,
  onRemove,
}: {
  accounts: Account[]
  onEdit: (account: Account) => void
  onClose?: (account: Account) => void
  onRemove?: (account: Account) => void
}) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>名称</TableHead>
          <TableHead>类型</TableHead>
          <TableHead>币种</TableHead>
          <TableHead>机构 / 账号</TableHead>
          <TableHead>起始月份</TableHead>
          <TableHead className="w-36 text-right">操作</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {accounts.map((account) => (
          <TableRow key={account.id}>
            <TableCell>
              <div className="flex flex-col">
                <Link
                  to={`/accounts/${account.id}`}
                  className="hover:text-primary font-medium underline-offset-4 hover:underline"
                >
                  {account.name}
                </Link>
                {account.note ? (
                  <span className="text-muted-foreground max-w-56 truncate text-xs">
                    {account.note}
                  </span>
                ) : null}
              </div>
            </TableCell>
            <TableCell className="text-muted-foreground text-xs">
              {accountTypeLabel(account.accountType)}
            </TableCell>
            <TableCell className="text-muted-foreground text-xs">{account.currency}</TableCell>
            <TableCell className="text-muted-foreground text-xs">
              {[account.institution, displayAccountNo(account.accountNoMasked)]
                .filter(Boolean)
                .join(" · ") || "—"}
            </TableCell>
            <TableCell className="text-muted-foreground text-xs">
              {formatPeriod(account.startPeriod)}
            </TableCell>
            <TableCell className="text-right">
              <div className="flex justify-end gap-1">
                <Button variant="ghost" size="sm" onClick={() => onEdit(account)}>
                  编辑
                </Button>
                {onClose && !account.endPeriod ? (
                  <Button variant="ghost" size="sm" onClick={() => onClose(account)}>
                    停用
                  </Button>
                ) : null}
                {onRemove ? (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`删除账户 ${account.name}`}
                    title={`删除账户 ${account.name}`}
                    onClick={() => onRemove(account)}
                  >
                    <Trash2 />
                  </Button>
                ) : null}
              </div>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
