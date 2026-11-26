import { useState, type ReactNode } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import {
  FileDown,
  FolderOpen,
  HardDriveDownload,
  Monitor,
  Moon,
  Pencil,
  RotateCcw,
  Sun,
  type LucideIcon,
} from "lucide-react"

import { Service as ExportService } from "@bindings/accountant/internal/export"
import { BackupService, SettingsService } from "@bindings/accountant/internal/store"
import type { BackupInfo, Settings } from "@bindings/accountant/internal/store"
import { ConfirmDialog } from "@/components/confirm-dialog"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import {
  PageDescription,
  PageHeader,
  PageTitle,
  QueryError,
  EmptyState,
} from "@/components/page-header"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { useSetTheme, type Theme } from "@/hooks/use-theme-setting"
import { formatDateTime } from "@/lib/dates"
import { errorMessage } from "@/lib/errors"

/** The three looks, in the order the switch shows them. */
const THEMES: { value: Theme; label: string; icon: LucideIcon }[] = [
  { value: "light", label: "浅色", icon: Sun },
  { value: "dark", label: "深色", icon: Moon },
  { value: "system", label: "跟随系统", icon: Monitor },
]

/** SettingsPage shows the current preferences and edits them in a dialog. */
export function SettingsPage() {
  const queryClient = useQueryClient()
  const settings = useQuery({ queryKey: ["settings"], queryFn: () => SettingsService.Get() })
  const locations = useQuery({ queryKey: ["locations"], queryFn: () => BackupService.Locations() })
  const backups = useQuery({ queryKey: ["backups"], queryFn: () => BackupService.ListBackups() })

  const [editing, setEditing] = useState<Settings | null>(null)
  const [restoring, setRestoring] = useState<BackupInfo | null>(null)
  const current = settings.data
  const exportFolder = useQuery({
    queryKey: ["export-folder"],
    queryFn: () => ExportService.Folder(),
  })
  const exportNow = useMutation({
    mutationFn: () => ExportService.Export(),
    onSuccess: (result) =>
      toast.success(`已导出 ${(result.files ?? []).length} 个 CSV 文件`, {
        description: result.dir,
      }),
    onError: (error) => toast.error(errorMessage(error)),
  })
  const setTheme = useSetTheme()
  // The switch shows the choice at once; the stored setting follows a moment later.
  const theme = setTheme.isPending ? setTheme.variables : (current?.theme as Theme | undefined)

  const save = useMutation({
    mutationFn: (input: Settings) => SettingsService.Set(input),
    onSuccess: () => {
      toast.success("设置已保存")
      setEditing(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const backupNow = useMutation({
    mutationFn: () => BackupService.BackupNow(),
    onSuccess: () => {
      toast.success("备份完成")
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const restore = useMutation({
    mutationFn: (backup: BackupInfo) => BackupService.Restore(backup.name),
    onSuccess: (_, backup) => {
      toast.success(`已恢复到 ${formatDateTime(backup.createdAt)} 的数据`)
      setRestoring(null)
      void queryClient.invalidateQueries()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <div>
      <PageHeader>
        <div>
          <PageTitle>设置</PageTitle>
          <PageDescription>外观、备份与数据导出</PageDescription>
        </div>
      </PageHeader>

      {settings.isError || backups.isError || locations.isError ? (
        <QueryError
          message={errorMessage(settings.error ?? backups.error ?? locations.error)}
          onRetry={() => {
            void settings.refetch()
            void backups.refetch()
            void locations.refetch()
          }}
          retrying={settings.isFetching || backups.isFetching || locations.isFetching}
        />
      ) : null}

      <div className="grid gap-4">
        {/* Auto-backup retention lives in the backup card, not here, because it
            is about backups. */}
        <Card>
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <CardTitle>外观</CardTitle>
                <CardDescription>跟随系统：随 Windows 深浅色切换</CardDescription>
              </div>
              <ThemeToggle
                value={theme}
                disabled={!current}
                onChange={(next) =>
                  setTheme.mutate(next, { onError: (error) => toast.error(errorMessage(error)) })
                }
              />
            </div>
          </CardHeader>
        </Card>

        <Card>
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <CardTitle>备份</CardTitle>
                {/* When the app backs up by itself: BackupOnceADay before the
                    day's first change, and writeBackup before a restore and
                    before a migration (internal/store). */}
                <CardDescription>每天第一次修改前自动备份；恢复、升级前也会备份</CardDescription>
              </div>
              <div className="flex gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => void BackupService.OpenBackupFolder()}
                >
                  <FolderOpen /> 打开文件夹
                </Button>
                <Button size="sm" onClick={() => backupNow.mutate()} disabled={backupNow.isPending}>
                  <HardDriveDownload /> {backupNow.isPending ? "备份中…" : "立即备份"}
                </Button>
              </div>
            </div>
          </CardHeader>
          <CardContent className="grid gap-4">
            <div className="border-b pb-3">
              <SettingRow
                label="自动备份保留"
                description="超出的最早一份自动删除；手动备份不受影响"
              >
                <span className="text-sm font-medium tabular-nums">
                  {!current
                    ? "—"
                    : current.autoBackupKeep > 0
                      ? `${current.autoBackupKeep} 份`
                      : "全部保留"}
                </span>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!current}
                  onClick={() => current && setEditing(current)}
                >
                  <Pencil /> 修改
                </Button>
              </SettingRow>
            </div>
            {!backups.isSuccess ? null : (backups.data ?? []).length === 0 ? (
              <EmptyState
                title="还没有备份"
                description="每天第一次修改前会自动备份一份；想现在留一份，就点「立即备份」。"
                action={
                  <Button
                    className="mt-2"
                    variant="outline"
                    size="sm"
                    onClick={() => backupNow.mutate()}
                    disabled={backupNow.isPending}
                  >
                    <HardDriveDownload /> {backupNow.isPending ? "备份中…" : "立即备份"}
                  </Button>
                }
              />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>时间</TableHead>
                    <TableHead>来源</TableHead>
                    <TableHead className="text-right">大小</TableHead>
                    <TableHead className="w-24 text-right">操作</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(backups.data ?? []).map((backup) => (
                    <TableRow key={backup.name}>
                      <TableCell className="text-sm tabular-nums">
                        {formatDateTime(backup.createdAt)}
                      </TableCell>
                      <TableCell className="text-muted-foreground text-xs">
                        {backup.kind === "manual" ? "手动" : "自动"}
                      </TableCell>
                      <TableCell className="num text-muted-foreground text-xs">
                        {(backup.size / 1024).toFixed(1)} KB
                      </TableCell>
                      <TableCell className="text-right">
                        <Button variant="ghost" size="sm" onClick={() => setRestoring(backup)}>
                          <RotateCcw /> 恢复
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
          <CardContent>
            <p className="text-muted-foreground truncate text-xs select-text">
              数据：{locations.data?.dataFile ?? "—"}
            </p>
            <p className="text-muted-foreground truncate text-xs select-text">
              备份：{locations.data?.backupDir ?? "—"}
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <CardTitle>导出</CardTitle>
                {/* One CSV per dataset, UTF-8 with a BOM so Excel opens the
                    Chinese headers directly (internal/export). */}
                <CardDescription>全部数据导出为 CSV，Excel 可直接打开</CardDescription>
              </div>
              <div className="flex gap-2">
                <Button variant="outline" size="sm" onClick={() => void ExportService.OpenFolder()}>
                  <FolderOpen /> 打开文件夹
                </Button>
                <Button size="sm" onClick={() => exportNow.mutate()} disabled={exportNow.isPending}>
                  <FileDown /> {exportNow.isPending ? "导出中…" : "导出 CSV"}
                </Button>
              </div>
            </div>
          </CardHeader>
          <CardContent>
            <p className="text-muted-foreground truncate text-xs select-text">
              导出：{exportFolder.data ?? "—"}
            </p>
          </CardContent>
        </Card>
      </div>

      <SettingsDialog
        draft={editing}
        saving={save.isPending}
        onClose={() => setEditing(null)}
        onSave={(input) => save.mutate(input)}
      />

      <ConfirmDialog
        open={restoring !== null}
        title="恢复这份备份？"
        description={
          restoring
            ? `当前数据会先备份，再换成 ${formatDateTime(restoring.createdAt)} 的备份。`
            : undefined
        }
        confirmLabel="恢复"
        destructive
        busy={restore.isPending}
        onCancel={() => setRestoring(null)}
        onConfirm={() => {
          if (restoring) {
            restore.mutate(restoring)
          }
        }}
      />
    </div>
  )
}

/** SettingRow is one preference: its name and effect on the left, its control on the right. */
function SettingRow({
  label,
  description,
  children,
}: {
  label: string
  description: string
  children: ReactNode
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 py-3 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <p className="text-sm font-medium">{label}</p>
        <p className="text-muted-foreground mt-0.5 text-xs">{description}</p>
      </div>
      <div className="flex items-center gap-3">{children}</div>
    </div>
  )
}

/**
 * ThemeToggle switches the theme where it is shown, with no dialog to open for a
 * choice that takes effect at once.
 */
function ThemeToggle({
  value,
  disabled,
  onChange,
}: {
  value?: Theme
  disabled: boolean
  onChange: (theme: Theme) => void
}) {
  return (
    <ToggleGroup
      type="single"
      value={value ?? ""}
      onValueChange={(next) => {
        if (next) {
          onChange(next as Theme)
        }
      }}
      disabled={disabled}
      spacing={0.5}
      className="bg-muted rounded-lg p-0.5"
      aria-label="外观"
    >
      {THEMES.map((theme) => (
        <ToggleGroupItem
          key={theme.value}
          value={theme.value}
          className="text-muted-foreground data-[state=on]:bg-background data-[state=on]:text-foreground dark:data-[state=on]:bg-foreground/15 h-7 gap-1.5 rounded-md px-3 text-xs hover:bg-transparent data-[state=on]:shadow-sm"
        >
          <theme.icon className="size-3.5" />
          {theme.label}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )
}

function SettingsDialog({
  draft,
  saving,
  onClose,
  onSave,
}: {
  draft: Settings | null
  saving: boolean
  onClose: () => void
  onSave: (input: Settings) => void
}) {
  return (
    <Dialog open={draft !== null} onOpenChange={(open) => (!open ? onClose() : undefined)}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>自动备份</DialogTitle>
        </DialogHeader>
        {draft ? (
          <SettingsFields draft={draft} saving={saving} onClose={onClose} onSave={onSave} />
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function SettingsFields({
  draft,
  saving,
  onClose,
  onSave,
}: {
  draft: Settings
  saving: boolean
  onClose: () => void
  onSave: (input: Settings) => void
}) {
  const [form, setForm] = useState(draft)

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        onSave(form)
      }}
    >
      <FieldGroup className="gap-4">
        <Field>
          <FieldLabel htmlFor="backup-keep">自动备份保留份数</FieldLabel>
          <Input
            id="backup-keep"
            type="number"
            min="1"
            max="999"
            value={form.autoBackupKeep}
            onChange={(event) =>
              setForm({ ...form, autoBackupKeep: Number(event.target.value) || 0 })
            }
          />
          <FieldDescription>1–999 份，超出的最早一份自动删除；手动备份不受影响</FieldDescription>
        </Field>
      </FieldGroup>

      <DialogFooter className="mt-6">
        <Button type="button" variant="outline" onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={saving}>
          {saving ? "保存中…" : "保存"}
        </Button>
      </DialogFooter>
    </form>
  )
}
