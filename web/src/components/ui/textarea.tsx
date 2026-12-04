import * as React from "react"
import { cn } from "@/lib/utils"

function Textarea({ className, ...props }: React.ComponentProps<"textarea">) {
  return (
    <textarea
      data-slot="textarea"
      className={cn(
        "flex field-sizing-content min-h-16 w-full rounded-[var(--control-radius)] border border-[var(--input)] bg-[var(--card)] px-[var(--control-px)] py-2 text-sm shadow-[var(--shadow)] transition-[color,box-shadow,border-color] outline-none placeholder:text-[var(--faint)] focus-visible:border-[var(--accent-text)] focus-visible:shadow-[var(--ring)] disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-[var(--destructive)]",
        className
      )}
      {...props}
    />
  )
}

export { Textarea }
