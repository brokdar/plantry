import { useSyncExternalStore } from "react"

const PHONE_QUERY = "(max-width: 767px)"

function watch(query: string) {
  return {
    subscribe(onChange: () => void) {
      if (typeof window.matchMedia !== "function") return () => {}
      const mq = window.matchMedia(query)
      mq.addEventListener("change", onChange)
      return () => mq.removeEventListener("change", onChange)
    },
    get() {
      return (
        typeof window.matchMedia === "function" &&
        window.matchMedia(query).matches
      )
    },
  }
}

const phone = watch(PHONE_QUERY)

/** Below 768 px: the board's day list and the bottom sheet. */
export function useIsPhone() {
  return useSyncExternalStore(phone.subscribe, phone.get)
}
