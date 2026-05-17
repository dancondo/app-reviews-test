import type { ButtonHTMLAttributes } from "react";

type Variant = "primary" | "ghost" | "outline";
type Size    = "sm" | "md";

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  size?:    Size;
}

const VARIANT_CLASSES: Record<Variant, string> = {
  primary: "bg-primary text-light hover:opacity-90 disabled:opacity-50",
  ghost:   "text-ink hover:bg-ink/5 disabled:opacity-50",
  outline: "border border-ink/10 bg-white text-ink hover:bg-ink/5 disabled:opacity-50",
};

const SIZE_CLASSES: Record<Size, string> = {
  sm: "px-3 py-1.5 text-sm font-medium",
  md: "px-4 py-2",
};

export function Button({
  variant = "primary",
  size    = "md",
  type    = "button",
  className = "",
  ...rest
}: ButtonProps) {
  const classes = `rounded ${VARIANT_CLASSES[variant]} ${SIZE_CLASSES[size]} ${className}`.trim();
  return <button type={type} className={classes} {...rest} />;
}
