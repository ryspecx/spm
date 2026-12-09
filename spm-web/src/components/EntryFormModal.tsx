import { useState, type FormEvent } from 'react'
import { client } from '../api/client'
import type { CreateEntryResult, EntryView, Snapshot } from '../types'
import { EyeIcon, EyeOffIcon } from './Icons'
import { Modal } from './Modal'

interface EntryFormModalProps {
  snapshot: Snapshot
  entry: EntryView | null
  onClose: () => void
  onSaved: (result: CreateEntryResult) => void
  onError: (message: string) => void
}

/** 新增 / 修改密码条目表单。 */
export function EntryFormModal({ snapshot, entry, onClose, onSaved, onError }: EntryFormModalProps) {
  const editing = entry !== null
  const [title, setTitle] = useState(entry?.title ?? '')
  const [category, setCategory] = useState(entry?.category ?? snapshot.categories[0] ?? snapshot.uncategory)
  const [account, setAccount] = useState(entry?.account ?? '')
  const [password, setPassword] = useState(editing ? '******' : '')
  const [bindEmail, setBindEmail] = useState(entry?.bind_email ?? '')
  const [bindPhone, setBindPhone] = useState(entry?.bind_phone ?? '')
  const [note, setNote] = useState(editing && entry.has_note ? '********' : '')
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function submit(event: FormEvent) {
    event.preventDefault()
    setError('')

    const trimmedTitle = title.trim()
    const trimmedAccount = account.trim()
    if (!trimmedTitle) {
      setError('请填写标题')
      return
    }
    if ([...trimmedTitle].length > 32) {
      setError('标题长度不能超过 32 个字符')
      return
    }
    if (!trimmedAccount) {
      setError('请填写账号')
      return
    }
    if ([...trimmedAccount].length > 64) {
      setError('账号长度不能超过 64 个字符')
      return
    }
    if (!editing && !password) {
      setError('请填写密码')
      return
    }
    if ([...password].length > 128) {
      setError('密码长度不能超过 128 个字符')
      return
    }
    if ([...bindEmail.trim()].length > 64) {
      setError('绑定邮箱长度不能超过 64 个字符')
      return
    }
    if ([...note].length > 1024) {
      setError('备注长度不能超过 1024 个字符')
      return
    }

    setBusy(true)
    try {
      const payload = {
        id: entry?.id,
        title: trimmedTitle,
        category,
        account: trimmedAccount,
        password,
        bind_email: bindEmail.trim(),
        bind_phone: bindPhone.trim(),
        note,
      }
      const result = editing ? await client.updateEntry({ ...payload, id: entry.id }) : await client.createEntry(payload)
      onSaved(result)
    } catch (err) {
      const message = err instanceof Error ? err.message : '保存失败'
      setError(message)
      onError(message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title={editing ? '修改密码条目' : '新增密码条目'}
      subtitle={editing ? '密码或备注保留掩码表示不修改对应字段' : '带 * 的字段为必填项'}
      onClose={onClose}
      width={640}
      footer={
        <>
          <button type="button" className="btn ghost" onClick={onClose} disabled={busy}>
            取消
          </button>
          <button type="submit" form="entry-form" className="btn primary" disabled={busy}>
            {busy ? '保存中…' : editing ? '保存修改' : '创建条目'}
          </button>
        </>
      }
    >
      <form id="entry-form" className="entry-form" onSubmit={submit}>
        <div className="form-grid">
          <label className="field">
            <span>标题 *</span>
            <input
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              maxLength={32}
              placeholder="例如：GitHub 账号"
              autoFocus
            />
          </label>
          <label className="field">
            <span>分类 *</span>
            <select value={category} onChange={(event) => setCategory(event.target.value)}>
              {snapshot.categories.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <label className="field">
            <span>账号 *</span>
            <input
              value={account}
              onChange={(event) => setAccount(event.target.value)}
              maxLength={64}
              placeholder="登录账号"
              spellCheck={false}
            />
          </label>
          <label className="field">
            <span>密码 *</span>
            <div className="input-wrap">
              <input
                type={showPassword ? 'text' : 'password'}
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                maxLength={128}
                placeholder={editing ? '保留 ****** 表示不修改' : '登录密码'}
                spellCheck={false}
              />
              <button
                type="button"
                className="input-tail"
                onClick={() => setShowPassword((value) => !value)}
                aria-label={showPassword ? '隐藏密码' : '显示密码'}
              >
                {showPassword ? <EyeOffIcon size={17} /> : <EyeIcon size={17} />}
              </button>
            </div>
          </label>
          <label className="field">
            <span>绑定邮箱</span>
            <input
              value={bindEmail}
              onChange={(event) => setBindEmail(event.target.value)}
              maxLength={64}
              placeholder="可选"
              spellCheck={false}
            />
          </label>
          <label className="field">
            <span>绑定手机号</span>
            <input
              value={bindPhone}
              onChange={(event) => setBindPhone(event.target.value)}
              maxLength={32}
              placeholder="可选"
              spellCheck={false}
            />
          </label>
        </div>
        <label className="field">
          <span>备注</span>
          <textarea
            value={note}
            onChange={(event) => setNote(event.target.value)}
            rows={5}
            maxLength={1024}
            placeholder={editing ? '保留 ******** 表示不修改备注' : '可选，最多 1024 个字符'}
          />
          <small className="field-hint">{note.length} / 1024</small>
        </label>
        {error ? <p className="form-error">{error}</p> : null}
        <p className="form-tip">同一分类下账号不能重复；密码与备注将使用独立隐私密钥加密。</p>
      </form>
    </Modal>
  )
}
