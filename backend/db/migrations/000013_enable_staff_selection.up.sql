ALTER TABLE tenant_booking_settings ALTER COLUMN is_staff_selection_enabled SET DEFAULT true;
UPDATE tenant_booking_settings SET is_staff_selection_enabled = true;
