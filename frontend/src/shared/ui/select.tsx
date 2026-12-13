"use client";
import * as SelectPrimitive from "@radix-ui/react-select";
import { Check, ChevronDown, ChevronUp } from "lucide-react";
import { forwardRef, type ButtonHTMLAttributes, type ReactNode } from "react";

// Radix reserves the empty string for clearing, so encode the "all" option.
const ALL = "__all__";
type SelectProps = {
  value: string;
  onValueChange: (value: string) => void;
  options: { value: string; label: string }[];
  label: string;
  className?: string;
  triggerContent?: ReactNode;
} & Pick<
  ButtonHTMLAttributes<HTMLButtonElement>,
  "id" | "name" | "onBlur" | "disabled" | "aria-invalid" | "aria-describedby"
>;

export const Select = forwardRef<HTMLButtonElement, SelectProps>(
  function Select(
    {
      value,
      onValueChange,
      options,
      label,
      className = "",
      name,
      disabled,
      triggerContent,
      ...triggerProps
    },
    ref,
  ) {
    return (
      <SelectPrimitive.Root
        value={value || ALL}
        onValueChange={(next) => onValueChange(next === ALL ? "" : next)}
        name={name}
        disabled={disabled}
      >
        <SelectPrimitive.Trigger
          className={`select-trigger ${className}`}
          aria-label={label}
          ref={ref}
          {...triggerProps}
        >
          {triggerContent ?? (
            <>
              <span className="select-value">
                <SelectPrimitive.Value />
              </span>
              <SelectPrimitive.Icon>
                <ChevronDown size={17} />
              </SelectPrimitive.Icon>
            </>
          )}
        </SelectPrimitive.Trigger>
        <SelectPrimitive.Portal>
          <SelectPrimitive.Content
            className="select-content"
            position="popper"
            sideOffset={7}
            collisionPadding={12}
          >
            <SelectPrimitive.ScrollUpButton className="select-scroll">
              <ChevronUp size={16} />
            </SelectPrimitive.ScrollUpButton>
            <SelectPrimitive.Viewport className="select-viewport">
              {options.map((option) => (
                <SelectPrimitive.Item
                  className="select-item"
                  key={option.value}
                  value={option.value || ALL}
                >
                  <SelectPrimitive.ItemText>
                    {option.label}
                  </SelectPrimitive.ItemText>
                  <SelectPrimitive.ItemIndicator>
                    <Check size={16} />
                  </SelectPrimitive.ItemIndicator>
                </SelectPrimitive.Item>
              ))}
            </SelectPrimitive.Viewport>
            <SelectPrimitive.ScrollDownButton className="select-scroll">
              <ChevronDown size={16} />
            </SelectPrimitive.ScrollDownButton>
          </SelectPrimitive.Content>
        </SelectPrimitive.Portal>
      </SelectPrimitive.Root>
    );
  },
);
