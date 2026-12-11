INSERT INTO sessions (id, cwd, repository, summary, created_at) VALUES
    ('coord-0000', '/work/app', 'example/app', 'Plan the story', '2026-01-15T10:00:00.000Z'),
    ('stored-only', NULL, 'example/other', 's', '2026-01-15 10:30:00'),
    ('11111111-1111-1111-1111-111111111111', NULL, 'example/app', 's', '2026-01-15T10:02:00.000Z'),
    ('before', NULL, 'example/app', 's', '2026-01-15T09:00:00.000Z'),
    ('yesterday', NULL, 'example/app', 's', '2026-01-14T11:00:00.000Z'),
    ('no-turns', NULL, 'example/app', 's', '2026-01-15T10:31:00.000Z');
INSERT INTO turns (session_id, turn_index, user_message) VALUES
    ('stored-only', 0, 'Block S0
body'),
    ('11111111-1111-1111-1111-111111111111', 0, 'Block B1
body'),
    ('before', 0, 'Block OLD'),
    ('yesterday', 0, 'Block OLDER');
INSERT INTO assistant_usage_events
    (session_id, model, reasoning_effort, input_tokens, cache_read_tokens, output_tokens, agent_id,
     parent_tool_call_id, total_nano_aiu, request_multiplier) VALUES
    ('stored-only', 'claude-sonnet-5.5', 'high', 1000, 400, 50, NULL, NULL, 200000000000, 1.5),
    ('stored-only', 'claude-opus-5.5', NULL, NULL, NULL, NULL, 'rev', NULL, NULL, NULL),
    ('11111111-1111-1111-1111-111111111111', 'gpt-example', 'low', 9, 0, 0, NULL, NULL, NULL, NULL),
    ('coord-0000', 'claude-haiku-5.5', 'low', 70, 0, 0, 'ag', 't2', NULL, NULL);
