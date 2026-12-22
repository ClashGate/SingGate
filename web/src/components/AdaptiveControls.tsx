import { useRef, type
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
import { GlassInput, type GlassInputSize } from '@/components/liquid-glass/glass-input'
import { GlassSelect } from '@/components/liquid-glass/glass-select'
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

  if (!liquid) {
    return (
      <button
        type={type}
        className={`${legacyTone[tone]} ${legacySize(size)} ${className}`}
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

  if (!liquid) {
    return (
      <a className={`${legacyTone[tone]} ${legacySize(size)} ${className}`} {...rest}>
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
    ComponentProps<typeof GlassInput>,
    'size' | 'className' | 'inputClassName' | 'clearable' | 'clearLabel' | 'start' | 'end' | 'value'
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
  const liquid = useLiquidTheme()
  const inputRef = useRef<HTMLInputElement>(null)
  const hasEnd = !!end || clearable

  if (!liquid) {
    const legacyHeight = size === 'sm' ? 'h-8 px-3 text-xs' : size === 'lg' ? 'h-12 px-4 text-base' : 'h-10 px-3.5 text-sm'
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
        className={`sg-input w-full ${legacyHeight} ${start ? 'pl-9' : ''} ${hasEnd ? 'pr-10' : ''} ${inputClassName}`}
        {...(rest as InputHTMLAttributes<HTMLInputElement>)}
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

  return (
    <GlassInput
      tint={0.48}
      blur={0}
      size={size as GlassInputSize}
      className={`sg-field-input ${className}`}
      inputClassName={inputClassName}
      clearable={clearable}
      clearLabel={clearLabel}
      start={start}
      end={end}
      {...rest}
    />
  )
}

export interface SgSelectOption {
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
  const liquid = useLiquidTheme()

  if (liquid) {
    return (
      <GlassSelect
        tempo="quick"
        label={label}
        value={value}
        onValueChange={(next) => {
          if (next !== null) onValueChange(next)
        }}
        options={[...options]}
        placeholder={placeholder}
        disabled={disabled}
        name={name}
        className={`sg-field-select w-full ${className}`}
      />
    )
  }

  return (
    <div className={className}>
      <label htmlFor={id} className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>
        {label}
      </label>
      <select
        id={id}
        value={value}
        onChange={(event) => onValueChange(event.target.value)}
        disabled={disabled}
        name={name}
        className="sg-input w-full h-10 px-3 text-sm"
      >
        {placeholder && <option value="" disabled>{placeholder}</option>}
        {options.map((option) => (
          <option key={option.value} value={option.value} disabled={option.disabled}>
            {option.label}
          </option>
        ))}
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
