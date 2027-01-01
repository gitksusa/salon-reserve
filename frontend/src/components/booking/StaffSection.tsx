import { NO_NOMINATION, type BookingSalon, type StaffChoice } from '@/lib/booking/salon'
import OptionCard from './OptionCard'
import { optionListStyle } from './parts'

type Props = {
  headingId: string
  // Empty when nobody can be nominated any more
  staff: BookingSalon['staff']
  selected: StaffChoice
  disabled: boolean
  onChange: (choice: string) => void
}

export default function StaffSection({ headingId, staff, selected, disabled, onChange }: Props) {
  const options = [
    { id: NO_NOMINATION, name: '指名しない', profile: '空いている担当者が対応します。' },
    ...staff,
  ]
  return (
    <div role="radiogroup" aria-labelledby={headingId} style={optionListStyle}>
      {options.map((s) => (
        <OptionCard
          key={s.id}
          type="radio"
          id={`staff-${s.id}`}
          name="staff"
          title={s.name}
          description={s.profile}
          checked={selected === s.id}
          disabled={disabled}
          onChange={() => onChange(s.id)}
        />
      ))}
    </div>
  )
}
