import { useRef, type AnchorHTMLAttributes, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode } from 'react'

type ButtonTone = 'primary' | 'secondary' | 'danger' | 'quiet'
type ControlSize = 'sm' | 'md' | 'lg'

interface SgButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  tone?: ButtonTone
  size?: ControlSize
  icon?: ReactNode
  iconPosition?: 'start' | 'end'
}

const toneClasses: Record<ButtonTone, string> = {
  primary: 'sg-btn-primary',
  secondary: 'sg-btn-secondary',
  danger: 'sg-btn-danger',
  quiet: 'sg-btn-secondary',
}

function sizeClass(size: ControlSize): string {
  if (size === 'sm') return 'sg-btn-sm'
  if (size === 'lg') return 'sg-btn-lg'
  return 'sg-btn-md'
}

export function SgButton({
  tone = 'secondary', size = 'sm', icon, iconPosition = 'start', className = '', children, type = 'button', ...rest
}: SgButtonProps) {
  return (
    <button type={type} className={`${toneClasses[tone]} ${sizeClass(size)} ${className}`} {...rest}>
      {icon && iconPosition === 'start' ? icon : null}
      {children}
      {icon && iconPosition === 'end' ? icon : null}
    </button>
  )
}

interface SgLinkButtonProps extends AnchorHTMLAttributes<HTMLAnchorElement> {
  tone?: ButtonTone
  size?: ControlSize
  icon?: ReactNode
  iconPosition?: 'start' | 'end'
}

export function SgLinkButton({
  tone = 'secondary', size = 'sm', icon, iconPosition = 'start', className = '', children, ...rest
}: SgLinkButtonProps) {
  return (
    <a className={`${toneClasses[tone]} ${sizeClass(size)} ${className}`} {...rest}>
      {icon && iconPosition === 'start' ? icon : null}
      {children}
      {icon && iconPosition === 'end' ? icon : null}
    </a>
  )
}

interface SgInputProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'size'> {
  size?: ControlSize
  inputClassName?: string
  clearable?: boolean
  clearLabel?: string
  start?: ReactNode
  end?: ReactNode
}

export function SgInput({
  size = 'md', className = '', inputClassName = '', clearable = false, clearLabel = 'Clear input', start, end, ...rest
}: SgInputProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const sizeClasses = size === 'sm' ? 'h-8 px-3 text-xs' : size === 'lg' ? 'h-12 px-4 text-base' : 'h-10 px-3.5 text-sm'
  const hasEnd = !!end || clearable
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
      className={`sg-input w-full ${sizeClasses} ${start ? 'pl-9' : ''} ${hasEnd ? 'pr-10' : ''} ${inputClassName}`}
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

export interface SgSelectOption { value: string; label: ReactNode; disabled?: boolean }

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
  id, label, value, onValueChange, options, placeholder, disabled, name, className = '',
}: SgSelectProps) {
  return (
    <div className={className}>
      <label htmlFor={id} className="block text-xs font-medium mb-1.5" style={{ color: 'var(--sg-text-secondary)' }}>{label}</label>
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
          <option key={option.value} value={option.value} disabled={option.disabled}>{option.label}</option>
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

export function SgTabs({ value, onValueChange, options, ariaLabel, className = '' }: SgTabsProps) {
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
