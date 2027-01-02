-- name: SetTakeoutSetting :exec
UPDATE locations
SET takeout_enabled = @enabled, takeout_lead_minutes = @lead_minutes, takeout_per_time = @per_time, updated_at = now()
WHERE id = @id;
