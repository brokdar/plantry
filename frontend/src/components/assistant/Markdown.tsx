import ReactMarkdown, { type Components } from "react-markdown"
import remarkGfm from "remark-gfm"

import { cn } from "@/lib/utils"

type Tag = "p" | "ul" | "ol" | "li" | "strong" | "a" | "code" | "pre"

/** An element of the reply with the panel's classes; react-markdown's `node`
 *  prop must not reach the DOM. */
function styled<T extends Tag>(Tag: T, classes: string, extra?: object) {
  const El = Tag as React.ElementType
  return function StyledElement({
    node,
    className,
    ...props
  }: React.ComponentProps<T> & { node?: unknown }) {
    void node
    return <El className={cn(classes, className)} {...extra} {...props} />
  }
}

const block = "my-2 first:mt-0 last:mb-0"

/** The typography tailwind's `prose` would give, from design tokens: a
 *  paragraph gap of 8 px, a list item gap of 4 px, headings as weight only
 *  (the panel is narrow, no size jump). */
const heading = styled("p", `${block} font-semibold`)
const components: Components = {
  p: styled("p", block),
  ul: styled("ul", `${block} list-disc space-y-1 pl-5`),
  ol: styled("ol", `${block} list-decimal space-y-1 pl-5`),
  li: styled("li", "pl-0.5 marker:text-ink-muted"),
  strong: styled("strong", "font-semibold"),
  h1: heading,
  h2: heading,
  h3: heading,
  h4: heading,
  h5: heading,
  h6: heading,
  a: styled(
    "a",
    "text-accent underline underline-offset-2 hover:no-underline",
    {
      target: "_blank",
      rel: "noreferrer noopener",
    }
  ),
  code: styled("code", "rounded-tag bg-panel-sunken px-1 py-0.5 text-small"),
  pre: styled(
    "pre",
    "my-2 overflow-x-auto rounded-cell bg-panel-sunken p-3 text-small [&_code]:bg-transparent [&_code]:p-0"
  ),
}

/** An assistant reply: markdown, unboxed, in the panel's text styles. */
export function Markdown({ text }: { text: string }) {
  return (
    <div className="text-body text-pretty break-words text-ink">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        components={components}
        // react-markdown sanitizes by default; skipHtml prevents raw HTML.
        skipHtml
      >
        {text || " "}
      </ReactMarkdown>
    </div>
  )
}
