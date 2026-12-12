ALTER TABLE providers ADD COLUMN quota_switch_percent INTEGER NOT NULL DEFAULT 100 CHECK (quota_switch_percent IN (60,75,80,90,95,100));
ALTER TABLE providers ADD COLUMN quota_soft_limit_action TEXT NOT NULL DEFAULT 'continue' CHECK (quota_soft_limit_action IN ('continue','stop'));
