-- 为预设 AGI 见证者补齐代表审核范围。
-- 保留该账号已有申报范围；撤销的代理档案不会被重新启用。
UPDATE agent_profiles
SET agency_scope = CASE
    WHEN EXISTS (
        SELECT 1
        FROM unnest(string_to_array(agent_profiles.agency_scope, ',')) AS scopes(scope)
        WHERE lower(trim(scope)) = 'review'
    ) THEN agent_profiles.agency_scope
    ELSE concat_ws(',', NULLIF(trim(agent_profiles.agency_scope), ''), 'review')
END
WHERE user_id = 3
  AND revoked_at IS NULL;