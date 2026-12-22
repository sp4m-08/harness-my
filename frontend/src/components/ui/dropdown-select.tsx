import { useEffect, useId, useRef, useState } from "react";
import { Check, ChevronDown } from "lucide-react";
import { cn } from "@/lib/utils";

export interface DropdownOption {
  value: string;
  label: string;
  hint?: string;
  disabled?: boolean;
}

export interface DropdownGroup {
  label: string;
  options: DropdownOption[];
}

interface DropdownSelectProps {
  ariaLabel: string;
  value: string;
  onChange: (value: string) => void;
  options?: DropdownOption[];
  groups?: DropdownGroup[];
  prefix?: string;
  className?: string;
  menuClassName?: string;
}

export function DropdownSelect({
  ariaLabel,
  value,
  onChange,
  options,
  groups,
  prefix,
  className,
  menuClassName,
}: DropdownSelectProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const listId = useId();

  const resolvedGroups: DropdownGroup[] =
    groups ?? (options ? [{ label: "", options }] : []);
  const allOptions = resolvedGroups.flatMap((g) => g.options);
  const selected = allOptions.find((o) => o.value === value);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
      } else if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        const enabled = allOptions.filter((o) => !o.disabled);
        if (enabled.length === 0) return;
        const idx = enabled.findIndex((o) => o.value === value);
        const delta = e.key === "ArrowDown" ? 1 : -1;
        const nextIdx =
          idx === -1 ? 0 : (idx + delta + enabled.length) % enabled.length;
        onChange(enabled[nextIdx].value);
      } else if (e.key === "Enter") {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("mousedown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open, allOptions, value, onChange]);

  return (
    <div ref={rootRef} className={cn("relative", className)}>
      <button
        type="button"
        aria-label={ariaLabel}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={listId}
        onClick={() => setOpen((v) => !v)}
        className="flex h-7 w-full items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-900/95 px-2.5 text-xs text-zinc-100 transition-[transform,background-color,border-color] duration-150 ease-[var(--ease-out)] hover:border-zinc-700 hover:bg-zinc-800/80 active:scale-[0.97]"
      >
        <span className="truncate">
          {prefix ? (
            <span className="mr-1 text-zinc-400">{prefix}</span>
          ) : null}
          {selected?.label ?? (value || "Select...")}
        </span>
        <ChevronDown
          className={cn(
            "h-3.5 w-3.5 shrink-0 text-zinc-400 transition-transform duration-200 ease-[var(--ease-out)]",
            open && "rotate-180 text-zinc-200",
          )}
        />
      </button>

      <div
        id={listId}
        role="listbox"
        aria-label={ariaLabel}
        data-open={open}
        aria-hidden={!open}
        className={cn(
          "dropdown-panel absolute left-0 top-[calc(100%+6px)] z-50 max-h-72 min-w-[200px] max-w-[calc(100vw-1rem)] overflow-y-auto rounded-xl border border-zinc-800/90 bg-zinc-950/95 p-1 shadow-2xl backdrop-blur-xl",
          menuClassName,
        )}
      >
        {resolvedGroups.map((group, gi) => (
          <div key={group.label || gi} className={gi > 0 ? "mt-1 border-t border-zinc-800/70 pt-1" : ""}>
            {group.label && (
              <div className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider text-zinc-500">
                {group.label}
              </div>
            )}
            {group.options.map((opt) => {
              const isSelected = opt.value === value;
              return (
                <button
                  key={opt.value}
                  type="button"
                  role="option"
                  aria-selected={isSelected}
                  disabled={opt.disabled}
                  onClick={() => {
                    if (opt.disabled) return;
                    onChange(opt.value);
                    setOpen(false);
                  }}
                  className={cn(
                    "interactive-item flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs",
                    isSelected
                      ? "bg-zinc-800/90 font-medium text-white"
                      : "text-zinc-300 hover:bg-zinc-900 hover:text-white",
                    opt.disabled && "cursor-not-allowed opacity-45",
                  )}
                >
                  <div className="min-w-0 flex-1">
                    <div className="truncate">{opt.label}</div>
                    {opt.hint && (
                      <div className="truncate text-[10px] text-zinc-500">
                        {opt.hint}
                      </div>
                    )}
                  </div>
                  {isSelected && (
                    <Check className="h-3.5 w-3.5 shrink-0 text-emerald-400" />
                  )}
                </button>
              );
            })}
          </div>
        ))}
      </div>
    </div>
  );
}
