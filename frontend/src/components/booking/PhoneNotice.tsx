export const PHONE_ONLY_TEXT = 'この時間は、WEB予約の受付を締め切りました。お電話でご確認ください。'

type Props = {
  phone: string | undefined
  demoMode: boolean
}

export default function PhoneNotice({ phone, demoMode }: Props) {
  if (phone) {
    return (
      <>
        {' '}
        <a
          href={`tel:${phone}`}
          style={{ color: 'var(--mood-heading)', textDecoration: 'underline' }}
        >
          {phone}
        </a>
      </>
    )
  }
  return demoMode ? <> （デモのため番号は表示していません）</> : null
}
