"use client";

import { PlusIcon } from "lucide-react";
import { useTranslations } from "next-intl";
import { type ComponentProps, useState, useTransition } from "react";

import { ActionForm, FormError, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { MenuImage } from "@/components/menu-image";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import type { ActionState } from "@/lib/action-state";
import type { components } from "@/lib/api/schema";
import {
  copyGroup,
  editGroup,
  groupContent,
  type GroupDraft,
  newGroup,
  type OptionGroupContent,
  withoutNames,
} from "@/lib/option-groups";
import { replyOf } from "@/lib/reply";
import { shrinkImage } from "@/lib/shrink-image";

import { GroupEditor } from "../group-editor";
import { type SetCandidate, SetGroups } from "./set-groups";

type Item = components["schemas"]["MenuItem"];
type CreatePreset = (group: OptionGroupContent) => Promise<ActionState>;

const maxImageSize = 5 * 1024 * 1024;

export function ItemForm({
  action,
  createUpload,
  createPreset,
  presets,
  examples,
  categories,
  categoryId,
  candidates,
  item,
}: {
  action: ComponentProps<typeof ActionForm>["action"];
  createUpload: (contentType: string, size: number) => Promise<ActionState>;
  createPreset: CreatePreset;
  presets: OptionGroupContent[];
  examples: OptionGroupContent[];
  categories: { id: string; name: string }[];
  categoryId?: string;
  // 可以放進套餐的餐點。
  candidates: SetCandidate[];
  item?: Item;
}) {
  const t = useTranslations();
  const [uploading, setUploading] = useState(false);
  const [isSet, setIsSet] = useState((item?.setGroups.length ?? 0) > 0);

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
      {/* 沒有其他餐點時還不能組成套餐。 */}
      {(isSet || candidates.length > 0) && (
        <fieldset className="grid max-w-sm grid-cols-2 gap-2">
          <legend className="mb-2 font-medium">{t("Menu.kind")}</legend>
          {[false, true].map((set) => (
            <label
              key={String(set)}
              className="flex min-h-11 items-center justify-center rounded-lg border px-3 text-sm has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50"
            >
              <input type="radio" name="kind" checked={isSet === set} onChange={() => setIsSet(set)} className="sr-only" />
              {t(set ? "Menu.setMeal" : "Menu.single")}
            </label>
          ))}
        </fieldset>
      )}
      {isSet ? (
        <SetGroups initial={item?.setGroups ?? []} candidates={candidates} />
      ) : (
        <OptionGroups
          initial={item?.optionGroups ?? []}
          presets={presets}
          examples={examples}
          createPreset={createPreset}
        />
      )}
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

  // 先縮小並向 API 拿上傳許可，再由瀏覽器把檔案直接傳到 S3。
  async function upload(original: File) {
    setError(undefined);
    if (original.size > maxImageSize) {
      setError("image_too_large");
      return;
    }
    setUploading(true);
    try {
      const file = await shrinkImage(original);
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

function OptionGroups({
  initial,
  presets,
  examples: currentExamples,
  createPreset,
}: {
  initial: Item["optionGroups"];
  presets: OptionGroupContent[];
  examples: OptionGroupContent[];
  createPreset: CreatePreset;
}) {
  const t = useTranslations("Menu");
  const [groups, setGroups] = useState<GroupDraft[]>(() => initial.map(editGroup));
  // 還沒有自己的常用群組時才顯示範例。只在打開頁面時決定，
  // 否則按下「存為常用」之後，其他範例會突然消失。
  const [examples] = useState(presets.length === 0 ? currentExamples : []);
  const choices = [...presets, ...withoutNames(examples, presets)];
  const add = (group: GroupDraft) => setGroups((all) => [...all, group]);

  return (
    <fieldset className="flex flex-col gap-4">
      <legend className="mb-2 font-medium">{t("optionGroups")}</legend>
      <p className="text-sm text-muted-foreground">{t("optionGroupsHint")}</p>
      <input type="hidden" name="optionGroups" value={JSON.stringify(groups.map(groupContent))} />
      {groups.map((g) => (
        <div key={g.key} className="rounded-lg border p-4">
          <GroupEditor
            group={g}
            onChange={(next) => setGroups((all) => all.map((x) => (x.key === g.key ? next : x)))}
            onRemove={() => setGroups((all) => all.filter((x) => x.key !== g.key))}
          >
            <SavePreset group={g} presets={presets} createPreset={createPreset} />
          </GroupEditor>
        </div>
      ))}
      {choices.length > 0 && (
        <div role="group" aria-labelledby="use-preset" className="flex flex-wrap items-center gap-2">
          <span id="use-preset" className="text-sm text-muted-foreground">
            {t("usePreset")}
          </span>
          {choices.map((preset) => (
            <Button
              key={preset.name}
              type="button"
              variant="secondary"
              size="sm"
              // 同一道餐點不需要兩個相同的群組。
              disabled={groups.some((g) => g.name.trim() === preset.name)}
              focusableWhenDisabled
              onClick={() => add(copyGroup(preset))}
            >
              <PlusIcon aria-hidden />
              {preset.name}
            </Button>
          ))}
        </div>
      )}
      <Button type="button" variant="outline" className="self-start" onClick={() => add(newGroup())}>
        {t("addGroup")}
      </Button>
    </fieldset>
  );
}

// 把餐點上的群組存成常用。已經有同名的常用群組時不顯示。
function SavePreset({
  group,
  presets,
  createPreset,
}: {
  group: GroupDraft;
  presets: OptionGroupContent[];
  createPreset: CreatePreset;
}) {
  const t = useTranslations("Menu");
  const [pending, startTransition] = useTransition();
  const [savedName, setSavedName] = useState<string>();
  const [error, setError] = useState<string>();
  const { name, minSelect, maxSelect, options } = groupContent(group);
  const saved = savedName === name;
  if (!saved && presets.some((p) => p.name === name)) {
    return null;
  }
  return (
    <>
      <Button
        type="button"
        variant="ghost"
        size="sm"
        disabled={saved || pending || !name || options.some((o) => !o.name)}
        focusableWhenDisabled
        onClick={() =>
          startTransition(async () => {
            const result = await replyOf(createPreset({ name, minSelect, maxSelect, options }));
            setError(result.error);
            if (!result.error) {
              setSavedName(name);
            }
          })
        }
      >
        {saved ? t("presetSaved") : t("savePreset")}
      </Button>
      {error && (
        <div className="basis-full">
          <FormError code={error} />
        </div>
      )}
    </>
  );
}
