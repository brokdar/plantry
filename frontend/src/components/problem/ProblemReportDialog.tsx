import { useId, useState } from "react"
import { useTranslation } from "react-i18next"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from "@/components/ui/dialog"
import { Textarea } from "@/components/ui/textarea"
import {
  PROBLEM_CATEGORIES,
  PROBLEM_NOTE_MAX,
  sendProblemReport,
  type ProblemCategory,
} from "@/lib/api/problem-reports"
import {
  buildProblemReport,
  closeProblemReport,
  useProblemReportOpen,
} from "@/lib/problem-report"
import { cn } from "@/lib/utils"

/** "Something's wrong": a category, an optional note and Send. It needs no
 *  provider besides a mounted Toaster, so the error pages can host it too.
 *  A failed send keeps the category and note. */
export function ProblemReportDialog() {
  const { t } = useTranslation()
  const open = useProblemReportOpen()
  const noteId = useId()
  const [category, setCategory] = useState<ProblemCategory | null>(null)
  const [note, setNote] = useState("")
  const [sending, setSending] = useState(false)

  async function send() {
    if (!category || sending) return
    setSending(true)
    try {
      await sendProblemReport(buildProblemReport(category, note.trim()))
      toast.success(t("problem.sent"))
      setCategory(null)
      setNote("")
      closeProblemReport()
    } catch {
      toast.error(t("problem.failed"))
    } finally {
      setSending(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) closeProblemReport()
      }}
    >
      <DialogContent
        className="gap-4 bg-panel text-ink sm:max-w-md"
        data-testid="problem-dialog"
      >
        <DialogTitle className="text-h3 text-ink">
          {t("problem.title")}
        </DialogTitle>
        <DialogDescription className="text-small text-ink-muted">
          {t("problem.sent_along")}
        </DialogDescription>

        <fieldset className="flex flex-col gap-1">
          <legend className="mb-1 text-small text-ink-muted">
            {t("problem.category_label")}
          </legend>
          {PROBLEM_CATEGORIES.map((id) => (
            <label
              key={id}
              className={cn(
                "flex min-h-11 cursor-pointer items-center gap-3 rounded-cell border px-3 py-2 text-body transition-colors",
                "has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-accent",
                category === id
                  ? "border-accent bg-accent/10 text-ink"
                  : "border-line hover:bg-panel-sunken"
              )}
            >
              <input
                type="radio"
                name="problem-category"
                value={id}
                checked={category === id}
                onChange={() => setCategory(id)}
                className="size-4 accent-[var(--accent)]"
              />
              {t(`problem.categories.${id}`)}
            </label>
          ))}
        </fieldset>

        <div className="flex flex-col gap-1.5">
          <label htmlFor={noteId} className="text-small text-ink-muted">
            {t("problem.note_label")}
          </label>
          <Textarea
            id={noteId}
            value={note}
            maxLength={PROBLEM_NOTE_MAX}
            onChange={(e) => setNote(e.target.value)}
            className="min-h-24 rounded-cell text-body"
          />
        </div>

        <DialogFooter className="bg-transparent">
          <Button
            type="button"
            variant="outline"
            className="h-11 px-4 md:pointer-fine:h-9"
            onClick={closeProblemReport}
          >
            {t("common.cancel")}
          </Button>
          <Button
            type="button"
            className="h-11 px-4 md:pointer-fine:h-9"
            disabled={!category || sending}
            onClick={() => void send()}
          >
            {t("problem.send")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
