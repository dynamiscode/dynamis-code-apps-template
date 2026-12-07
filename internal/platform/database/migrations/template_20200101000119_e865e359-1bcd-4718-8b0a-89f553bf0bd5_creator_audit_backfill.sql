INSERT INTO workspace_creator_attributions (workspace_id, creator_user_id)
SELECT w.id, MIN(a.actor_user_id)
FROM workspaces w
JOIN audit_events a ON a.workspace_id = w.id AND a.target_key = w.id
LEFT JOIN users u ON u.id = a.actor_user_id
LEFT JOIN workspace_creator_attributions existing ON existing.workspace_id = w.id
WHERE existing.creator_user_id IS NULL
  AND a.target_type = 'workspace'
  AND a.outcome = 'success'
  AND a.event_type IN ('workspace.created', 'identity.bootstrap.completed')
GROUP BY w.id
HAVING COUNT(*) = 1 AND COUNT(u.id) = 1
ON CONFLICT (workspace_id) DO UPDATE SET creator_user_id = excluded.creator_user_id
WHERE workspace_creator_attributions.creator_user_id IS NULL;
