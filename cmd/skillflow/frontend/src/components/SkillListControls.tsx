import { ArrowDownAZ, ArrowUpAZ, Search } from 'lucide-react'
import { GlassTabs } from '@/components/liquid-glass'
import { GlassInput } from '@/components/liquid-glass/glass-input'
import { useLanguage } from '../contexts/LanguageContext'
import { SkillSortOrder } from '../lib/skillList'

type SkillListControlsProps = {
  search: string
  onSearchChange: (value: string) => void
  sortOrder: SkillSortOrder
  onSortOrderChange: (order: SkillSortOrder) => void
  placeholder?: string
  resultLabel?: string
  searchClassName?: string
}

export default function SkillListControls({
  search,
  onSearchChange,
  sortOrder,
  onSortOrderChange,
  placeholder,
  resultLabel,
  searchClassName = 'max-w-[520px]',
}: SkillListControlsProps) {
  const { t } = useLanguage()
  const effectivePlaceholder = placeholder ?? t('skillList.searchDefault')

  return (
    <div className="flex flex-1 flex-wrap items-center gap-2 min-w-[260px]">
      <GlassInput
        size="md"
        type="search"
        value={search}
        onValueChange={value => onSearchChange(value)}
        placeholder={effectivePlaceholder}
        clearLabel={t('common.clear')}
        start={<Search />}
        className={`flex-1 min-w-[220px] w-auto ${searchClassName}`}
      />

      <GlassTabs
        aria-label={t('skillList.sortLabel')}
        size="md"
        value={sortOrder}
        onValueChange={value => onSortOrderChange(value as SkillSortOrder)}
        highlightClassName="bg-[var(--bg-elevated)]"
        options={[
          { value: 'asc', label: 'A-Z', icon: <ArrowUpAZ />, 'aria-label': t('skillList.sortAscTitle') },
          { value: 'desc', label: 'Z-A', icon: <ArrowDownAZ />, 'aria-label': t('skillList.sortDescTitle') },
        ]}
      />

      {resultLabel && (
        <span className="font-mono text-xs whitespace-nowrap" style={{ color: 'var(--text-muted)' }}>
          {resultLabel}
        </span>
      )}
    </div>
  )
}