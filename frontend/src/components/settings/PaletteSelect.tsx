import * as Select from '@radix-ui/react-select';
import { Check, ChevronDown } from 'lucide-react';
import { useThemeStore } from '../../store/useThemeStore';
import { palettes } from '../../utils/theme';

export function PaletteSelect() {
  const { resolvedTheme, palette, setPalette } = useThemeStore();
  return (
    <Select.Root key={resolvedTheme} value={palette} onValueChange={setPalette}>
      <Select.Trigger
        aria-label="主题"
        className="inline-flex h-9 w-60 items-center justify-between gap-2 rounded-lg border border-border bg-card px-2.5 text-sm font-medium text-card-foreground shadow-2xs outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Select.Value />
        <Select.Icon>
          <ChevronDown className="h-4 w-4 text-muted-foreground" />
        </Select.Icon>
      </Select.Trigger>
      <Select.Portal>
        <Select.Content
          position="popper"
          align="end"
          sideOffset={6}
          collisionPadding={10}
          className="z-[80] max-h-[var(--radix-select-content-available-height)] min-w-[var(--radix-select-trigger-width)] overflow-hidden rounded-xl border border-border bg-popover p-1 text-popover-foreground shadow-lg"
        >
          <Select.Viewport>
            {palettes[resolvedTheme].map(({ id, label }) => (
              <Select.Item
                key={id}
                value={id}
                textValue={label}
                className="flex cursor-pointer items-center justify-between gap-3 rounded-lg px-2 py-1.5 text-sm font-medium outline-none data-highlighted:bg-accent"
              >
                <Select.ItemText>
                  <span className="flex items-center gap-2 whitespace-nowrap">
                    <span
                      aria-hidden="true"
                      className="palette-sample"
                      data-sample={id === 'default' ? resolvedTheme : id}
                    >
                      Aa
                    </span>
                    {label}
                  </span>
                </Select.ItemText>
                <Select.ItemIndicator>
                  <Check className="h-4 w-4 text-primary" />
                </Select.ItemIndicator>
              </Select.Item>
            ))}
          </Select.Viewport>
        </Select.Content>
      </Select.Portal>
    </Select.Root>
  );
}
