ALTER TABLE companies ADD COLUMN IF NOT EXISTS name text;
UPDATE companies SET name = 'ИП Компания 1' WHERE synthetic_u = 'U_67' AND (name IS NULL OR name = '');
UPDATE companies SET name = 'ООО Компания 2' WHERE synthetic_u = 'U_76' AND (name IS NULL OR name = '');
