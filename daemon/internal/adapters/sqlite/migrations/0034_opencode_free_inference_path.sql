UPDATE providers
SET base_url = 'https://opencode.ai/inference/openai/v1'
WHERE template_id = 'opencode-free'
  AND base_url = 'https://opencode.ai/zen/v1';
