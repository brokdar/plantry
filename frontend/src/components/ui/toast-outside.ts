/**
 * Radix calls a click on a toast a click outside the open dialog or sheet,
 * which closes it. A toast is part of the work in it (its Undo, for one),
 * so the dialog stays open.
 */
export function keepOpenOnToast<
  E extends { target: EventTarget | null; preventDefault(): void },
>(e: E, next?: (e: E) => void) {
  if ((e.target as Element | null)?.closest?.("[data-sonner-toaster]")) {
    e.preventDefault()
  }
  next?.(e)
}
