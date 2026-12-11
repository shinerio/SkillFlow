import { GlassMenu, GlassMenuContent, GlassMenuItem, GlassMenuTrigger } from '@/components/liquid-glass/glass-menu'
import { useLanguage } from '../contexts/LanguageContext'

interface MenuItem { label: string; onClick: () => void; danger?: boolean }
interface Props { x: number; y: number; items: MenuItem[]; onClose: () => void }

// A context menu at the pointer: an invisible trigger anchors the glass menu at (x, y).
export default function ContextMenu({ x, y, items, onClose }: Props) {
  const { t } = useLanguage()
  return (
    <div style={{ position: 'fixed', top: y, left: x, zIndex: 9999 }}>
      <GlassMenu open onOpenChange={open => { if (!open) onClose() }}>
        <GlassMenuTrigger aria-label={t('common.contextMenu')} className="pointer-events-none absolute h-px w-px opacity-0" />
        <GlassMenuContent side="bottom" align="start">
          {items.map((item, i) => (
            <GlassMenuItem
              key={i}
              destructive={item.danger}
              onSelect={() => { item.onClick(); onClose() }}
            >
              {item.label}
            </GlassMenuItem>
          ))}
        </GlassMenuContent>
      </GlassMenu>
    </div>
  )
}