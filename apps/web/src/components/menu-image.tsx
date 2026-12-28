import { cn } from "cn";
import { UtensilsIcon } from "lucide-react";
import Image from "next/image";

// 餐點圖片。旁邊一定有餐點名稱，所以 alt 是空的，螢幕閱讀器才不會唸兩次。
export function MenuImage({ src, className }: { src?: string; className?: string }) {
  return (
    <span
      className={cn(
        "relative flex shrink-0 items-center justify-center overflow-hidden rounded-md bg-muted text-muted-foreground",
        className,
      )}
    >
      {src ? (
        // unoptimized：圖片在 S3／CloudFront，由瀏覽器直接讀取，不經過 Next.js 轉檔。
        <Image src={src} alt="" fill unoptimized className="object-cover" />
      ) : (
        <UtensilsIcon className="size-5" aria-hidden />
      )}
    </span>
  );
}
