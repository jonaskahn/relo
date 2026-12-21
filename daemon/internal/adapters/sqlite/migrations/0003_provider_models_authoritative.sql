UPDATE models SET available = 0
WHERE source = 'modelsdev'
   OR (source = 'manual' AND provider_id IN (
        SELECT id FROM providers WHERE models_format <> 'none'));
