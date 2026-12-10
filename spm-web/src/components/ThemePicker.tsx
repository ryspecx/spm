import { DEFAULT_THEME, THEMES, type ThemeId, type ThemeScheme } from '../theme'
import { Modal } from './Modal'

interface ThemePickerProps {
  current: ThemeId
  onSelect: (theme: ThemeId) => void
  onClose: () => void
}

const GROUPS: { scheme: ThemeScheme; label: string }[] = [
  { scheme: 'dark', label: '深色风格' },
  { scheme: 'light', label: '浅色风格' },
]

/** 页面风格选择：六套主题即时预览与应用。 */
export function ThemePicker({ current, onSelect, onClose }: ThemePickerProps) {
  return (
    <Modal title="页面风格" subtitle="选择后立即生效，仅保存在当前浏览器" onClose={onClose} width={560}>
      {GROUPS.map((group) => (
        <section className="theme-group" key={group.scheme}>
          <h3 className="theme-group-label">{group.label}</h3>
          <div className="theme-grid">
            {THEMES.filter((theme) => theme.scheme === group.scheme).map((theme) => {
              const light = theme.scheme === 'light'
              return (
                <button
                  key={theme.id}
                  type="button"
                  className={`theme-option ${current === theme.id ? 'active' : ''}`}
                  onClick={() => onSelect(theme.id)}
                  aria-pressed={current === theme.id}
                >
                  <span
                    className="theme-preview"
                    data-theme={theme.id}
                    style={{
                      background: light
                        ? `linear-gradient(160deg, #ffffff, ${theme.surface})`
                        : `linear-gradient(160deg, ${theme.surface}, #05070b)`,
                    }}
                    aria-hidden="true"
                  >
                    <span
                      className="theme-preview-side"
                      style={{
                        background: `${theme.accent}${light ? '29' : '1f'}`,
                        borderColor: `${theme.accent}${light ? '59' : '4d'}`,
                      }}
                    />
                    <span className="theme-preview-main">
                      <span
                        className="theme-preview-row"
                        style={{ background: `${theme.secondary}${light ? '40' : '2e'}` }}
                      />
                      <span
                        className="theme-preview-row active"
                        style={{
                          background: `${theme.accent}${light ? '4d' : '3d'}`,
                          borderColor: `${theme.accent}${light ? '73' : '66'}`,
                        }}
                      />
                      <span
                        className="theme-preview-row"
                        style={{ background: `${theme.secondary}${light ? '40' : '2e'}` }}
                      />
                    </span>
                  </span>
                  <span className="theme-meta">
                    <span className="theme-name">
                      {theme.label}
                      {theme.id === DEFAULT_THEME ? <em className="theme-badge">默认</em> : null}
                    </span>
                    <span className="theme-desc">{theme.description}</span>
                  </span>
                </button>
              )
            })}
          </div>
        </section>
      ))}
      <p className="theme-note">当前风格：{THEMES.find((theme) => theme.id === current)?.label ?? ''}</p>
    </Modal>
  )
}
