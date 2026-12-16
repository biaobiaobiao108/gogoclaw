import { Fragment, useMemo } from "react"

import { parseAnsiSegments, wrapLogLine } from "@/lib/ansi-log"

type AnsiLogLineProps = {
  line: string
  wrapColumns?: number
}

export function AnsiLogLine({ line, wrapColumns }: AnsiLogLineProps) {
  const segments = useMemo(() => {
    return parseAnsiSegments(
      wrapColumns === undefined ? line : wrapLogLine(line, wrapColumns),
    )
  }, [line, wrapColumns])

  return (
    <div
      className={
        wrapColumns === undefined
          ? "break-normal whitespace-pre"
          : "break-normal whitespace-pre-wrap"
      }
    >
      {segments.map((segment, index) => (
        <Fragment key={`${index}-${segment.text.length}`}>
          <span style={segment.style}>{segment.text}</span>
        </Fragment>
      ))}
    </div>
  )
}
