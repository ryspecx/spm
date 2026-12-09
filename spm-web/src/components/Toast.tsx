interface ToastProps {
  message: string
  kind: 'info' | 'error'
}

/** 顶部轻提示。 */
export function Toast({ message, kind }: ToastProps) {
  return (
    <div className={`toast ${kind}`} role="status">
      {message}
    </div>
  )
}
