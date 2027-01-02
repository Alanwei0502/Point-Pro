package menu

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Alanwei0502/takotable/apps/api/internal/access"
	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/dbgen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/database"
)

// 常用選項群組只是範本：選用時由畫面複製一份到餐點上，之後兩邊互不影響。
// 所以這裡的修改與刪除都不會動到餐點，也不會動到顧客看到的菜單。

// ListOptionGroupPresets 回傳品牌的常用選項群組。
func (h *Handler) ListOptionGroupPresets(ctx context.Context, req apigen.ListOptionGroupPresetsRequestObject) (apigen.ListOptionGroupPresetsResponseObject, error) {
	res := apigen.ListOptionGroupPresets200JSONResponse{}
	err := h.asAdmin(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, _ access.Member) error {
		rows, err := q.ListOptionGroupPresets(ctx)
		if err != nil {
			return fmt.Errorf("查詢常用選項群組失敗：%w", err)
		}
		for _, r := range rows {
			preset := apigen.OptionGroupPreset{Id: r.ID, Name: r.Name, MinSelect: int(r.MinSelect), MaxSelect: int(r.MaxSelect)}
			if err := json.Unmarshal(r.Options, &preset.Options); err != nil {
				return fmt.Errorf("解析常用選項群組 %s 的選項失敗：%w", r.ID, err)
			}
			res = append(res, preset)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// CreateOptionGroupPreset 新增常用選項群組。
func (h *Handler) CreateOptionGroupPreset(ctx context.Context, req apigen.CreateOptionGroupPresetRequestObject) (apigen.CreateOptionGroupPresetResponseObject, error) {
	var id uuid.UUID
	err := h.asAdmin(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, m access.Member) error {
		options, err := presetOptions(req.Body)
		if err != nil {
			return err
		}
		id, err = q.CreateOptionGroupPreset(ctx, dbgen.CreateOptionGroupPresetParams{
			BrandID: m.BrandID, Name: req.Body.Name,
			MinSelect: int32(req.Body.MinSelect), MaxSelect: int32(req.Body.MaxSelect), Options: options,
		})
		return presetError(err)
	})
	if err != nil {
		return nil, err
	}
	return apigen.CreateOptionGroupPreset201JSONResponse{Id: id}, nil
}

// UpdateOptionGroupPreset 儲存常用選項群組。
func (h *Handler) UpdateOptionGroupPreset(ctx context.Context, req apigen.UpdateOptionGroupPresetRequestObject) (apigen.UpdateOptionGroupPresetResponseObject, error) {
	err := h.asAdmin(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, _ access.Member) error {
		options, err := presetOptions(req.Body)
		if err != nil {
			return err
		}
		n, err := q.UpdateOptionGroupPreset(ctx, dbgen.UpdateOptionGroupPresetParams{
			ID: req.Preset, Name: req.Body.Name,
			MinSelect: int32(req.Body.MinSelect), MaxSelect: int32(req.Body.MaxSelect), Options: options,
		})
		return mustAffect(n, presetError(err), "option group preset not found")
	})
	if err != nil {
		return nil, err
	}
	return apigen.UpdateOptionGroupPreset204Response{}, nil
}

// DeleteOptionGroupPreset 刪除常用選項群組。
func (h *Handler) DeleteOptionGroupPreset(ctx context.Context, req apigen.DeleteOptionGroupPresetRequestObject) (apigen.DeleteOptionGroupPresetResponseObject, error) {
	err := h.asAdmin(ctx, req.Brand, func(_ pgx.Tx, q *dbgen.Queries, _ access.Member) error {
		n, err := q.DeleteOptionGroupPreset(ctx, req.Preset)
		return mustAffect(n, err, "option group preset not found")
	})
	if err != nil {
		return nil, err
	}
	return apigen.DeleteOptionGroupPreset204Response{}, nil
}

// presetOptions 檢查內容，並把選項轉成存進資料庫的 JSON。
func presetOptions(in *apigen.OptionGroupPresetInput) ([]byte, error) {
	if err := checkSelectRange(in.MinSelect, in.MaxSelect, len(in.Options)); err != nil {
		return nil, err
	}
	options, err := json.Marshal(in.Options)
	if err != nil {
		return nil, fmt.Errorf("轉換選項失敗：%w", err)
	}
	return options, nil
}

func presetError(err error) error {
	if database.ViolatesUnique(err, "option_group_presets_name_key") {
		return apierr.Conflict("preset_name_taken", "option group preset name is already in use")
	}
	return err
}
