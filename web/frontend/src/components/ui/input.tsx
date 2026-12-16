import * as React from "react"

import { cn } from "@/lib/utils"

function Input({ className, type, ...props }: React.ComponentProps<"input">) {
  return (
    <input
      type={type}
      data-slot="input"
      className={cn(
        "border-input file:text-foreground placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-ring/35 aria-invalid:border-destructive bg-card h-9 w-full min-w-0 rounded-[var(--radius)] border px-3 py-1 text-base shadow-none transition-[color,border-color,box-shadow] duration-[var(--motion-state)] outline-none file:inline-flex file:h-7 file:border-0 file:bg-transparent file:text-sm file:font-medium focus-visible:ring-2 disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:ring-2 md:text-sm [@media(pointer:coarse)]:min-h-11",
        className,
      )}
      {...props}
    />
  )
}

export { Input }
