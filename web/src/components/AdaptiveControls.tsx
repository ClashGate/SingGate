import { useId, useRef, type
  AnchorHTMLAttributes,
  ButtonHTMLAttributes,
  ComponentProps,
  InputHTMLAttributes,
  ReactNode,
} from 'react'
import {
  GlassButton,
  GlassTabs,
  type GlassButtonSize,
} from '@/components/liquid-glass'
import { useLiquidTheme } from '@/lib/theme-context'

type ButtonTone = 'primary' | 'secondary' | 'danger' | 'quiet'
type ControlSize = 'sm' | 'md' | 'lg'

interface SgButtonProps
  extends Omit<
    ComponentProps<typeof GlassButton>,
    'children' | 'className' | 'size' | 'icon' | 'iconPosition' | 'material'
  > {
  tone?: ButtonTone
  size?: ControlSize
  icon?: ReactNode
  iconPosition?: 'start' | 'end'
  children?: ReactNode
  className?: string
}

const legacyTone: Record<ButtonTone, string> = {
  primary: 'sg-btn-primary',
  secondary: 'sg-btn-secondary',
  danger: 'sg-btn-danger',
  quiet: 'sg-btn-secondary',
}

const glassTone: Record<ButtonTone, string> = {
  primary: 'bg-[#0565df] text-white',
  secondary: '',
  danger: 'bg-[#d6324b] text-white',
  quiet: '',
}

function legacySize(size: ControlSize): string {
  return size === 'sm' ? 'sg-btn-sm' : size === 'lg' ? 'sg-btn-lg' : 'sg-btn-md'
}

export function SgButton({
  tone = 'secondary',
  size = 'sm',
  icon,
  iconPosition = 'start',
  className = '',
  children,
  type = 'button',
  ...rest
}: SgButtonProps) {
  const liquid = useLiquidTheme()

  // Keep WebGL refraction on prominent md/lg controls; render repeated sm row/card
  // buttons as lightweight CSS translucent glass to cut active WebGL lenses by >50%.
  if (!liquid || size === 'sm') {
    return (
      <button
        type={type}
        className={`${legacyTone[tone]} ${legacySize(size)} ${liquid && !children && icon ? 'sg-icon-only' : ''} ${className}`}
        {...(rest as ButtonHTMLAttributes<HTMLButtonElement>)}
      >
        {icon && iconPosition === 'start' ? icon : null}
        {children}
        {icon && iconPosition === 'end' ? icon : null}
      </button>
    )
  }

  return (
    <GlassButton
      type={type}
      material={tone === 'primary' || tone === 'danger' ? 'tinted' : 'clear'}
      size={size as GlassButtonSize}
      icon={icon}
      iconPosition={iconPosition}
      tint={tone === 'quiet' ? 0.25 : 0.44}
      tempo="quick"
      className={`sg-lens-button ${!children && icon ? 'sg-icon-only' : ''} ${glassTone[tone]} ${className}`}
      {...rest}
    >
      {children}
    </GlassButton>
  )
}

interface SgLinkButtonProps extends AnchorHTMLAttributes<HTMLAnchorElement> {
  tone?: ButtonTone
  size?: ControlSize
  icon?: ReactNode
  iconPosition?: 'start' | 'end'
}

export function SgLinkButton({
  tone = 'secondary',
  size = 'sm',
  icon,
  iconPosition = 'start',
  className = '',
  children,
  ...rest
}: SgLinkButtonProps) {
  const liquid = useLiquidTheme()

  if (!liquid || size === 'sm') {
    return (
      <a className={`${legacyTone[tone]} ${legacySize(size)} ${liquid && !children && icon ? 'sg-icon-only' : ''} ${className}`} {...rest}>
        {icon && iconPosition === 'start' ? icon : null}
        {children}
        {icon && iconPosition === 'end' ? icon : null}
      </a>
    )
  }

  return (
    <GlassButton
      asChild
      material={tone === 'primary' || tone === 'danger' ? 'tinted' : 'clear'}
      size={size as GlassButtonSize}
      icon={icon}
      iconPosition={iconPosition}
      tint={tone === 'quiet' ? 0.25 : 0.44}
      tempo="quick"
      className={`sg-lens-button ${!children && icon ? 'sg-icon-only' : ''} ${glassTone[tone]} ${className}`}
    >
      <a {...rest}>
        {children}
      </a>
    </GlassButton>
  )
}

interface SgInputProps
  extends Omit<
    InputHTMLAttributes<HTMLInputElement>,
    'size' | 'className' | 'value'
  > {
  size?: ControlSize
  className?: string
  inputClassName?: string
  clearable?: boolean
  clearLabel?: string
  start?: ReactNode
  end?: ReactNode
  value?: string
}

export function SgInput({
  size = 'md',
  className = '',
  inputClassName = '',
  clearable = false,
  clearLabel,
  start,
  end,
  ...rest
}: SgInputProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const hasEnd = !!end || clearable

  const fieldHeight = size === 'sm' ? 'h-8 px-3 text-xs' : size === 'lg' ? 'h-12 px-4 text-base' : 'h-10 px-3.5 text-sm'
  const clear = () => {
    const input = inputRef.current
    if (!input) return
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(input, '')
    input.dispatchEvent(new Event('input', { bubbles: true }))
    input.focus()
  }
  const input = (
    <input
      ref={inputRef}
      className={`sg-input w-full ${fieldHeight} ${start ? 'pl-9' : ''} ${hasEnd ? 'pr-10' : ''} ${inputClassName}`}
      {...rest}
    />
  )
  if (!start && !hasEnd) return <div className={className}>{input}</div>
  return (
    <div className={`relative ${className}`}>
      {start && <span className="sg-input-adornment left-3">{start}</span>}
      {input}
      {hasEnd && (
        <span className="sg-input-adornment right-1.5">
          {end}
          {clearable && (
            <button type="button" className="sg-input-clear" aria-label={clearLabel} title={clearLabel} onClick={clear}>
              <span aria-hidden="true">×</span>
            </button>
          )}
        </span>
      )}
    </div>
  )
}

export interface SgSelectOption {
  group?: string
  value: string
  label: ReactNode
  disabled?: boolean
}

interface SgSelectProps {
  id?: string
  label: ReactNode
  value: string
  onValueChange: (value: string) => void
  options: readonly SgSelectOption[]
  placeholder?: string
  disabled?: boolean
  name?: string
  className?: string
}

export function SgSelect({
  id,
  label,
  value,
  onValueChange,
  options,
  placeholder,
  disabled,
  name,
  className = '',
}: SgSelectProps) {
  const generatedId = useId()
  const fieldId = id ?? generatedId
  const groups = new Map<string, ReactNode[]>()
  for (const { value, label, disabled, group = '' } of options) {
    if (!groups.has(group)) groups.set(group, [])
    groups.get(group)!.push(<option key={value} value={value} disabled={disabled}>{label}</option>)
  }
  return (
    <div className={className}>
      <label
        htmlFor={fieldId}
        title={typeof label === 'string' ? label : undefined}
        className="block text-xs font-medium leading-4 truncate mb-1.5"
        style={{ color: 'var(--sg-text-secondary)' }}
      >
        {label}
      </label>
      {/* React hoists this stylesheet once. Older browsers retain the native picker. */}
      <style href="sg-select" precedence="controls">{`
        @supports (appearance: base-select) {
          select.sg-input.sg-select, .sg-select::picker(select) { appearance: base-select; }
          select.sg-input.sg-select {
            display: inline-flex;
            align-items: center;
            padding-block: 0;
            line-height: 1.25rem;
          }
          .sg-select::picker-icon { display: none; }
          .sg-select::picker(select) {
            padding: 4px;
            border: 1px solid var(--sg-border);
            border-radius: var(--radius-xl);
            background: var(--sg-surface);
            color: var(--sg-text);
            box-shadow: var(--sg-shadow-modal);
            max-height: min(20rem, 50vh);
            overflow-y: auto;
          }
          .sg-select optgroup { color: var(--sg-text-muted); font-size: 12px; padding: 4px; }
          .sg-select optgroup + optgroup { border-top: 1px solid var(--sg-border); }
          .sg-select optgroup option { color: var(--sg-text); font-weight: 400; }
          .sg-select option {
            align-items: center;
            line-height: 1.25rem;
            padding: 8px 12px;
            border-radius: var(--radius-lg);
            font-size: 0.875rem;
            overflow-wrap: anywhere;
          }
          .sg-select option:enabled:hover { background: var(--sg-surface-hover); }
          .sg-select option:checked { background: var(--sg-accent-soft); color: var(--sg-accent-text); }
          .sg-select option:focus-visible { outline: 2px solid var(--sg-accent); outline-offset: -2px; }
          .sg-select option:disabled { opacity: 0.55; }
        }
      `}</style>
      <select
        id={fieldId}
        value={value}
        onChange={(event) => onValueChange(event.target.value)}
        disabled={disabled}
        name={name}
        className="sg-input sg-select w-full h-10 px-3.5 text-sm"
      >
        {placeholder && <option value="" disabled>{placeholder}</option>}
        {Array.from(groups, ([label, children]) => label
          ? <optgroup key={label} label={label}>{children}</optgroup>
          : children)}
      </select>
    </div>
  )
}

interface SgTabsProps {
  value: string
  onValueChange: (value: string) => void
  options: readonly { value: string; label: ReactNode }[]
  ariaLabel: string
  className?: string
}

export function SgTabs({
  value,
  onValueChange,
  options,
  ariaLabel,
  className = '',
}: SgTabsProps) {
  const liquid = useLiquidTheme()

  if (liquid) {
    return (
      <GlassTabs
        aria-label={ariaLabel}
        value={value}
        onValueChange={onValueChange}
        options={[...options]}
        className={className}
      />
    )
  }

  return (
    <div role="radiogroup" aria-label={ariaLabel} className={`sg-segmented ${className}`}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          role="radio"
          aria-checked={value === option.value}
          className={value === option.value ? 'is-active' : ''}
          onClick={() => onValueChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  )
}
