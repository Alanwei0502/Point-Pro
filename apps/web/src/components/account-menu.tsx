import { getTranslations } from "next-intl/server";

import { LocaleSwitcher } from "@/components/locale-switcher";
import { Button } from "@/components/ui/button";
import { currentEmail } from "@/lib/auth/session";

// 目前登入的帳號、語言與登出。
export async function AccountMenu() {
  const [t, email] = await Promise.all([getTranslations("AppHome"), currentEmail()]);
  return (
    <div className="flex items-center gap-3">
      <span className="hidden text-sm text-muted-foreground sm:inline">{email}</span>
      <LocaleSwitcher />
      <form action="/auth/logout" method="post">
        <Button type="submit" variant="outline">
          {t("logout")}
        </Button>
      </form>
    </div>
  );
}
