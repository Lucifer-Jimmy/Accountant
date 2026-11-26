import type * as React from "react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty"
import { cn } from "@/lib/utils"

function PageHeader({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      className={cn("mb-6 flex flex-wrap items-center justify-between gap-3", className)}
      {...props}
    />
  )
}

function PageTitle({ className, ...props }: React.ComponentProps<"h1">) {
  return <h1 className={cn("text-xl font-semibold tracking-tight", className)} {...props} />
}

function PageDescription({ className, ...props }: React.ComponentProps<"p">) {
  return <p className={cn("text-muted-foreground text-sm", className)} {...props} />
}

/** EmptyState says there is nothing to show yet, and what to do next. */
function EmptyState({
  title,
  description,
  action,
}: {
  title: string
  description?: string
  action?: React.ReactNode
}) {
  return (
    <Empty className="border border-dashed">
      <EmptyHeader>
        <EmptyTitle>{title}</EmptyTitle>
        {description ? <EmptyDescription>{description}</EmptyDescription> : null}
      </EmptyHeader>
      {action ? <EmptyContent>{action}</EmptyContent> : null}
    </Empty>
  )
}

/**
 * QueryError says a read failed and offers to try again. It must never look like
 * the empty state, which would wrongly tell the user they have no history.
 */
function QueryError({
  message,
  onRetry,
  retrying,
}: {
  message: string
  onRetry: () => void
  retrying?: boolean
}) {
  return (
    <Alert variant="destructive">
      <AlertTitle>读取失败，不是数据丢失</AlertTitle>
      <AlertDescription className="gap-2">
        <p className="text-muted-foreground select-text">{message}</p>
        <Button variant="outline" size="sm" onClick={onRetry} disabled={retrying}>
          {retrying ? "重试中…" : "重试"}
        </Button>
      </AlertDescription>
    </Alert>
  )
}

export { PageHeader, PageTitle, PageDescription, EmptyState, QueryError }
