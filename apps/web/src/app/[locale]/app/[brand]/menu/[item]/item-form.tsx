"use client";

import { useTranslations } from "next-intl";
import { type ComponentProps, useState } from "react";

import { ActionForm, FormError, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { MenuImage } from "@/components/menu-image";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import type { ActionState } from "@/lib/action-state";
import type { components } from "@/lib/api/schema";

type Item = components["schemas"]["MenuItem"];
// key 只給 React 辨識每一列，不會送出；id 是資料庫原有的 ID，新增的沒有。
type OptionDraft = { key: string; id?: string; name: string; priceDelta: number };
type GroupDraft = {
  key: string;
  id?: string;
  name: string;
  minSelect: number;
  maxSelect: number;
  options: OptionDraft[];
};

const maxImageSize = 5 * 1024 * 1024;

export function ItemForm({
  action,
  createUpload,
  categories,
  categoryId,
  item,
}: {
  action: ComponentProps<typeof ActionForm>["action"];
  createUpload: (contentType: string, size: number) => Promise<ActionState>;
  categories: { id: string; name: string }[];
  categoryId?: string;
  item?: Item;
}) {
  const t = useTranslations();
  const [uploading, setUploading] = useState(false);

  return (
    <ActionForm action={action} className="flex flex-col gap-6">
      <ImageField createUpload={createUpload} initial={item} uploading={uploading} setUploading={setUploading} />
      <Field name="name" label={t("Menu.itemName")} defaultValue={item?.name} {...nameInput} />
      <Field name="categoryId" label={t("Menu.category")}>
        <NativeSelect id="categoryId" name="categoryId" defaultValue={categoryId}>
          {categories.map((c) => (
            <NativeSelectOption key={c.id} value={c.id}>
              {c.name}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </Field>
      <Field
        name="price"
        label={t("Menu.price")}
        type="number"
        min={0}
        max={1000000}
        step={1}
        required
        defaultValue={item?.price}
        className="w-32"
      />
      <Field name="description" label={t("Menu.description")}>
        <Textarea id="description" name="description" maxLength={500} defaultValue={item?.description} />
      </Field>
      <OptionGroups initial={item?.optionGroups ?? []} />
      <SubmitButton size="lg" disabled={uploading}>
        {t("Common.save")}
      </SubmitButton>
    </ActionForm>
  );
}

function ImageField({
  createUpload,
  initial,
  uploading,
  setUploading,
}: {
  createUpload: (contentType: string, size: number) => Promise<ActionState>;
  initial?: Pick<Item, "imageKey" | "imageUrl">;
  uploading: boolean;
  setUploading: (value: boolean) => void;
}) {
  const t = useTranslations("Menu");
  const [image, setImage] = useState({ key: initial?.imageKey, url: initial?.imageUrl });
  const [error, setError] = useState<string>();

  // 先向 API 拿上傳許可，再由瀏覽器把檔案直接傳到 S3。
  async function upload(file: File) {
    setError(undefined);
    if (file.size > maxImageSize) {
      setError("image_too_large");
      return;
    }
    setUploading(true);
    try {
      const { data, error } = await createUpload(file.type, file.size);
      if (!data) {
        setError(error);
        return;
      }
      const response = await fetch(data.uploadUrl, {
        method: "PUT",
        headers: { "Content-Type": file.type },
        body: file,
      });
      if (!response.ok) {
        throw new Error(`上傳失敗：${response.status}`);
      }
      setImage({ key: data.imageKey, url: data.imageUrl });
    } catch (cause) {
      console.error(cause);
      setError("upload_failed");
    } finally {
      setUploading(false);
    }
  }

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-4">
        <MenuImage src={image.url} className="size-24" />
        <Field name="imageFile" label={t("image")} hint={uploading ? t("uploading") : t("imageHint")}>
          <Input
            id="imageFile"
            aria-describedby="imageFile-hint"
            type="file"
            accept="image/jpeg,image/png,image/webp"
            disabled={uploading}
            onChange={(event) => {
              const file = event.target.files?.[0];
              if (file) {
                void upload(file);
              }
            }}
          />
        </Field>
        {image.key && (
          <Button type="button" variant="ghost" size="sm" onClick={() => setImage({ key: undefined, url: undefined })}>
            {t("removeImage")}
          </Button>
        )}
      </div>
      <input type="hidden" name="imageKey" value={image.key ?? ""} />
      <FormError code={error} />
    </div>
  );
}

const newOption = (): OptionDraft => ({ key: crypto.randomUUID(), name: "", priceDelta: 0 });

function OptionGroups({ initial }: { initial: Item["optionGroups"] }) {
  const t = useTranslations("Menu");
  const [groups, setGroups] = useState<GroupDraft[]>(() =>
    initial.map((g) => ({ ...g, key: g.id, options: g.options.map((o) => ({ ...o, key: o.id })) })),
  );

  const patch = (key: string, change: Partial<GroupDraft>) =>
    setGroups((all) => all.map((g) => (g.key === key ? { ...g, ...change } : g)));
  const patchOption = (group: GroupDraft, key: string, change: Partial<OptionDraft>) =>
    patch(group.key, { options: group.options.map((o) => (o.key === key ? { ...o, ...change } : o)) });

  const payload = groups.map(({ id, name, minSelect, maxSelect, options }) => ({
    id,
    name: name.trim(),
    minSelect,
    maxSelect,
    options: options.map((o) => ({ id: o.id, name: o.name.trim(), priceDelta: o.priceDelta })),
  }));

  return (
    <fieldset className="flex flex-col gap-4">
      <legend className="mb-2 font-medium">{t("optionGroups")}</legend>
      <p className="text-sm text-muted-foreground">{t("optionGroupsHint")}</p>
      <input type="hidden" name="optionGroups" value={JSON.stringify(payload)} />
      {groups.map((g) => (
        <div key={g.key} className="flex flex-col gap-3 rounded-lg border p-4">
          <div className="flex flex-wrap items-end gap-3">
            <Field
              id={`${g.key}-name`}
              name=""
              label={t("groupName")}
              value={g.name}
              onChange={(e) => patch(g.key, { name: e.target.value })}
              {...nameInput}
            />
            <Field
              id={`${g.key}-min`}
              name=""
              label={t("minSelect")}
              type="number"
              min={0}
              max={g.maxSelect}
              required
              className="w-20"
              value={g.minSelect}
              onChange={(e) => patch(g.key, { minSelect: e.target.valueAsNumber || 0 })}
            />
            <Field
              id={`${g.key}-max`}
              name=""
              label={t("maxSelect")}
              type="number"
              min={1}
              max={g.options.length}
              required
              className="w-20"
              value={g.maxSelect}
              onChange={(e) => patch(g.key, { maxSelect: e.target.valueAsNumber || 0 })}
            />
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => setGroups((all) => all.filter((x) => x.key !== g.key))}
            >
              {t("removeGroup")}
            </Button>
          </div>
          {g.options.map((o) => (
            <div key={o.key} className="flex items-center gap-2">
              <Input
                aria-label={t("optionName")}
                placeholder={t("optionName")}
                value={o.name}
                onChange={(e) => patchOption(g, o.key, { name: e.target.value })}
                {...nameInput}
              />
              <Input
                aria-label={t("priceDelta")}
                type="number"
                min={0}
                max={1000000}
                required
                className="w-28"
                value={o.priceDelta}
                onChange={(e) => patchOption(g, o.key, { priceDelta: e.target.valueAsNumber || 0 })}
              />
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={g.options.length === 1}
                onClick={() => patch(g.key, { options: g.options.filter((x) => x.key !== o.key) })}
              >
                {t("removeOption")}
              </Button>
            </div>
          ))}
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="self-start"
            onClick={() => patch(g.key, { options: [...g.options, newOption()] })}
          >
            {t("addOption")}
          </Button>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        className="self-start"
        onClick={() =>
          setGroups((all) => [
            ...all,
            { key: crypto.randomUUID(), name: "", minSelect: 1, maxSelect: 1, options: [newOption()] },
          ])
        }
      >
        {t("addGroup")}
      </Button>
    </fieldset>
  );
}
