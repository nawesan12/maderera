import { cn } from "@/lib/utils"

/**
 * La silueta de lo que está por llegar. Hundida, como el estado vacío: el
 * panel la escribía a mano en seis lugares con `bg-hundida` y este componente
 * pintaba `bg-muted`, otro gris (consistencia visual, 28/12/2026).
 */
function Skeleton({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="skeleton"
      className={cn("animate-pulse rounded-md bg-hundida", className)}
      {...props}
    />
  )
}

export { Skeleton }
