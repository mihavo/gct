import { mergeProps } from "@base-ui/react/merge-props"
import { useRender } from "@base-ui/react/use-render"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "cn"

const badgeVariants = cva("inline-flex w-fit shrink-0 items-center whitespace-nowrap", {
  variants: {
    variant: {
      secondary: "bg-secondary text-secondary-foreground",
      destructive: "bg-destructive text-white",
      outline: "text-muted-foreground inset-ring inset-ring-border",
      old: "text-muted-foreground inset-ring inset-ring-control",
      ghost: "text-muted-foreground",
      healthy: "bg-healthy-soft text-healthy-text",
      unhealthy: "bg-destructive-soft text-destructive-text",
      unknown: "bg-unknown-soft text-unknown",
    },
    size: {
      pill: "h-[22px] rounded-full px-2.5 text-sm",
      status:
        "h-[26px] gap-1.5 rounded-full pr-3 pl-[9px] text-[0.875rem]/[1.125rem] font-medium",
      tag: "h-5 rounded-[5px] px-1.5 text-xs font-medium",
    },
  },
  compoundVariants: [
    { variant: "ghost", size: "tag", className: "px-0 font-normal" },
  ],
  defaultVariants: {
    variant: "secondary",
    size: "tag",
  },
})

function Badge({
  className,
  variant,
  size,
  render,
  ...props
}: useRender.ComponentProps<"span"> & VariantProps<typeof badgeVariants>) {
  return useRender({
    defaultTagName: "span",
    props: mergeProps<"span">(
      {
        className: cn(badgeVariants({ variant, size }), className),
      },
      props
    ),
    render,
    state: {
      slot: "badge",
      variant,
    },
  })
}

export { Badge, badgeVariants }
