import * as S from "@radix-ui/react-switch";
import { cn } from "@/lib/utils";

export function Switch({ className, ...props }: React.ComponentProps<typeof S.Root>) {
  return (
    <S.Root
      className={cn(
        "inline-flex h-[18px] w-8 shrink-0 cursor-default items-center rounded-full border border-transparent bg-surface-3 p-px transition-colors data-[state=checked]:bg-accent disabled:opacity-50",
        className,
      )}
      {...props}
    >
      <S.Thumb className="block size-3.5 rounded-full bg-white shadow-sm transition-transform duration-150 ease-(--ease-soft) data-[state=checked]:translate-x-[14px]" />
    </S.Root>
  );
}
