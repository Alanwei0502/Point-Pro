import { ClientMessages } from "@/components/client-messages";

// 示範動畫直接使用後台的文字，所以送整份翻譯。
export default function SiteLayout({ children }: LayoutProps<"/[locale]/site">) {
  return <ClientMessages>{children}</ClientMessages>;
}
