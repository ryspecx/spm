import { useEffect, useRef, useState } from 'react'
import { CloseIcon, HeartIcon } from './Icons'

type Props = {
  onClose: () => void
}

type DonationCode = {
  id: 'wechat' | 'alipay'
  name: string
  image: string
  hint: string
}

const CODES: DonationCode[] = [
  { id: 'wechat', name: '微信打赏', image: '/donate/wechat.png', hint: '使用微信扫一扫' },
  { id: 'alipay', name: '支付宝打赏', image: '/donate/alipay.jpg', hint: '使用支付宝扫一扫' },
]

export function DonationDialog({ onClose }: Props) {
  const closeRef = useRef(onClose)
  closeRef.current = onClose

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeRef.current()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  return (
    <div
      className="modal-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose()
      }}
    >
      <div className="modal donation" role="dialog" aria-modal="true" aria-labelledby="donation-title">
        <header className="modal-head">
          <div>
            <span className="eyebrow">开源 · 免费</span>
            <h2 id="donation-title">支持 SPM</h2>
          </div>
          <button type="button" className="icon-btn ghost" onClick={onClose} aria-label="关闭">
            <CloseIcon size={18} />
          </button>
        </header>

        <div className="donation-body">
          <div className="donation-intro">
            <HeartIcon size={20} />
            <p>
              SPM 是开源项目，永久免费，不限条目与分类。如果它帮到了你，欢迎扫码请作者喝杯咖啡。
            </p>
          </div>

          <div className="donation-grid">
            {CODES.map((code) => (
              <DonationCodeCard key={code.id} code={code} />
            ))}
          </div>

          <p className="donation-note">打赏完全自愿，不影响任何功能。</p>
        </div>

        <footer className="modal-foot">
          <div className="modal-actions">
            <button type="button" className="btn ghost" onClick={onClose}>
              关闭
            </button>
          </div>
        </footer>
      </div>
    </div>
  )
}

function DonationCodeCard({ code }: { code: DonationCode }) {
  const [missing, setMissing] = useState(false)

  return (
    <article className={`donation-code ${code.id}`}>
      <div className="donation-code-head">
        <i aria-hidden="true" />
        <b>{code.name}</b>
      </div>
      <div className="donation-qr">
        {missing ? (
          <div className="donation-placeholder">
            <span>收款码待配置</span>
            <code>{code.image}</code>
          </div>
        ) : (
          <img src={code.image} alt={`${code.name}收款码`} onError={() => setMissing(true)} />
        )}
      </div>
      <p>{code.hint}</p>
    </article>
  )
}
