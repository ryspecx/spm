import { useState } from 'react'
import alipayQr from '../assets/donate-alipay.svg'
import wechatQr from '../assets/donate-wechat.svg'
import { Modal } from './Modal'

interface DonateModalProps {
  onClose: () => void
}

/** 打赏弹窗：支付宝与微信两种真实收款二维码。 */
export function DonateModal({ onClose }: DonateModalProps) {
  const [method, setMethod] = useState<'alipay' | 'wechat'>('alipay')
  const isAlipay = method === 'alipay'

  return (
    <Modal title="自愿打赏" subtitle="如果 spm 对你有帮助，欢迎请作者喝杯咖啡" onClose={onClose} width={460}>
      <div className="donate-tabs">
        <button type="button" className={isAlipay ? 'active alipay' : ''} onClick={() => setMethod('alipay')}>
          支付宝
        </button>
        <button type="button" className={!isAlipay ? 'active wechat' : ''} onClick={() => setMethod('wechat')}>
          微信
        </button>
      </div>
      <div className="donate-qr">
        <img src={isAlipay ? alipayQr : wechatQr} alt={isAlipay ? '支付宝打赏二维码' : '微信打赏二维码'} />
        <p>{isAlipay ? '支付宝扫码打赏' : '微信扫码打赏'}</p>
        <small>感谢支持，金额随意</small>
      </div>
      <p className="donate-note">打赏完全自愿，不影响任何功能使用。感谢你的支持。</p>
    </Modal>
  )
}
