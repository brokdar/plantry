import { useMutation } from "@tanstack/react-query"
import { Download, Upload } from "lucide-react"
import { useRef, useState } from "react"
import { useTranslation } from "react-i18next"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { ApiError } from "@/lib/api/client"
import { EXPORT_URL, getImportStatus, importData } from "@/lib/api/data"

import { SettingRow } from "./SettingRow"

/** How often and how long the page asks whether the restarted server runs
 *  on the imported data. */
const POLL_MS = 500
const WAIT_MS = 120_000

type Outcome = "done" | "failed" | "timeout"

/** Waits through the server's restart until it reports the import's end.
 *  While it restarts the requests fail; those are expected. */
async function waitForImport(id: string): Promise<Outcome> {
  const until = Date.now() + WAIT_MS
  while (Date.now() < until) {
    await new Promise((r) => setTimeout(r, POLL_MS))
    try {
      const s = await getImportStatus(id)
      if (s.state === "done" || s.state === "failed") return s.state
    } catch {
      // restarting
    }
  }
  return "timeout"
}

/** A file size in kB below 1 MB, else in MB, in the reader's locale. */
function fileSize(bytes: number, locale: string): string {
  const mb = bytes >= 1e6
  return new Intl.NumberFormat(locale, {
    style: "unit",
    unit: mb ? "megabyte" : "kilobyte",
    maximumFractionDigits: mb ? 1 : 0,
  }).format(Math.max(mb ? bytes / 1e6 : bytes / 1e3, mb ? 0 : 1))
}

/** Download a copy of all data, and replace all data with a copy. */
export function DataTransferRows({
  reload = () => window.location.reload(),
}: {
  reload?: () => void
}) {
  const { t } = useTranslation()
  return (
    <>
      <SettingRow
        label={t("settings_page.data_transfer.export_label")}
        description={t("settings_page.data_transfer.export_effect")}
      >
        <Button
          asChild
          variant="outline"
          className="self-start pointer-coarse:h-11"
        >
          <a href={EXPORT_URL} download data-testid="data-export">
            <Download data-icon="inline-start" strokeWidth={1.5} aria-hidden />
            {t("settings_page.data_transfer.export_button")}
          </a>
        </Button>
      </SettingRow>
      <ImportRow reload={reload} />
    </>
  )
}

function ImportRow({ reload }: { reload: () => void }) {
  const { t, i18n } = useTranslation()
  const input = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File | null>(null)
  const [stage, setStage] = useState<"upload" | "restart">("upload")

  const run = useMutation({
    mutationFn: async (f: File) => {
      setStage("upload")
      const { id } = await importData(f)
      setStage("restart")
      return waitForImport(id)
    },
    onSuccess: (outcome) => {
      if (outcome === "done") reload()
    },
  })

  const close = (open: boolean) => {
    if (open || run.isPending) return
    setFile(null)
    run.reset()
  }

  const size = file ? fileSize(file.size, i18n.language) : ""

  let status: string | null = null
  if (run.isPending) {
    status = t(`settings_page.data_transfer.stage_${stage}`)
  } else if (run.data === "failed") {
    status = t("settings_page.data_transfer.failed")
  } else if (run.data === "timeout") {
    status = t("settings_page.data_transfer.timeout")
  } else if (run.data === "done") {
    status = t("settings_page.data_transfer.stage_done")
  } else if (run.error) {
    status = t(
      run.error instanceof ApiError ? run.error.messageKey : "error.server"
    )
  }
  const finished = run.data === "failed" || run.data === "timeout"

  return (
    <SettingRow
      label={t("settings_page.data_transfer.import_label")}
      description={t("settings_page.data_transfer.import_effect")}
      htmlFor="data-import-file"
    >
      <input
        ref={input}
        id="data-import-file"
        type="file"
        accept=".zip,application/zip"
        className="sr-only"
        tabIndex={-1}
        data-testid="data-import-file"
        onChange={(e) => {
          setFile(e.target.files?.[0] ?? null)
          e.target.value = ""
        }}
      />
      <Button
        type="button"
        variant="outline"
        className="self-start pointer-coarse:h-11"
        onClick={() => input.current?.click()}
        data-testid="data-import-choose"
      >
        <Upload data-icon="inline-start" strokeWidth={1.5} aria-hidden />
        {t("settings_page.data_transfer.import_button")}
      </Button>

      <Dialog open={file !== null} onOpenChange={close}>
        <DialogContent showCloseButton={false} data-testid="data-import-dialog">
          <DialogHeader>
            <DialogTitle>
              {t("settings_page.data_transfer.confirm_title")}
            </DialogTitle>
            <DialogDescription>
              {t("settings_page.data_transfer.confirm_body", {
                name: file?.name ?? "",
                size,
              })}
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-2 text-small text-ink">
            <p>{t("settings_page.data_transfer.keeps_title")}</p>
            <ul className="flex list-disc flex-col gap-1 pl-5 text-ink-muted">
              <li>{t("settings_page.data_transfer.keeps_keys")}</li>
              <li>{t("settings_page.data_transfer.keeps_ai")}</li>
              <li>{t("settings_page.data_transfer.keeps_log")}</li>
            </ul>
            <p className="text-ink-muted">
              {t("settings_page.data_transfer.backup_note")}
            </p>
          </div>
          <p
            role="status"
            aria-live="polite"
            className={
              run.error || finished
                ? "text-small text-danger"
                : "text-small text-ink"
            }
            data-testid="data-import-status"
          >
            {status}
          </p>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              className="h-11 md:pointer-fine:h-9"
              disabled={run.isPending}
              onClick={() => close(false)}
            >
              {finished || run.error ? t("common.close") : t("common.cancel")}
            </Button>
            {!finished && (
              <Button
                type="button"
                className="h-11 md:pointer-fine:h-9"
                disabled={run.isPending || run.data === "done" || !file}
                onClick={() => file && run.mutate(file)}
                data-testid="data-import-confirm"
              >
                {t("settings_page.data_transfer.confirm_button")}
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </SettingRow>
  )
}
