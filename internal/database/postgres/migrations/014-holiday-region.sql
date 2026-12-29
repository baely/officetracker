-- Public holidays: the region (ISO 3166-2 code, e.g. 'AU-VIC') whose public
-- holidays are prefilled on the user's calendar. Empty = no prefill.
ALTER TABLE "user_preferences"
ADD COLUMN IF NOT EXISTS "holiday_region" TEXT NOT NULL DEFAULT '';
