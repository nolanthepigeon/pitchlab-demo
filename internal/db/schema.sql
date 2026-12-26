CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  phone TEXT UNIQUE NOT NULL,
  role TEXT NOT NULL DEFAULT 'user',
  password_hash TEXT NOT NULL DEFAULT '',
  level INTEGER NOT NULL DEFAULT 0,
  tier_id TEXT NOT NULL DEFAULT 'tier_trial',
  pass_tier_id TEXT NOT NULL DEFAULT '',
  points INTEGER NOT NULL DEFAULT 340,
  eval_credits INTEGER NOT NULL DEFAULT 0,
  eval_free_used_date TEXT NOT NULL DEFAULT '',
  eval_free_used_count INTEGER NOT NULL DEFAULT 0,
  epoch INTEGER NOT NULL DEFAULT 0,
  initial_balance REAL NOT NULL DEFAULT 10000,
  low_balance REAL NOT NULL DEFAULT 10000,
  current_day INTEGER NOT NULL DEFAULT 1,
  current_match_date TEXT NOT NULL DEFAULT '',
  unlocked_days_json TEXT NOT NULL DEFAULT '[0]',
  unlocked_dates_json TEXT NOT NULL DEFAULT '[]',
  settled_matches_json TEXT NOT NULL DEFAULT '[0,1,2,3,4]',
  profile_json TEXT NOT NULL DEFAULT '{}',
  recharge_count INTEGER NOT NULL DEFAULT 0,
  recovery_used_json TEXT NOT NULL DEFAULT '{}',
  recovery_mode INTEGER NOT NULL DEFAULT 0,
  trial_done INTEGER NOT NULL DEFAULT 0,
  trial_grant_count INTEGER NOT NULL DEFAULT 0,
  last_grant_day INTEGER NOT NULL DEFAULT -1,
  last_grant_date TEXT NOT NULL DEFAULT '',
  pending_reonboard INTEGER NOT NULL DEFAULT 0,
  sub_until TEXT NOT NULL DEFAULT '',
  nudged_day INTEGER NOT NULL DEFAULT -1,
  breakers INTEGER NOT NULL DEFAULT 0,
  inbox_json TEXT NOT NULL DEFAULT '[]',
  crm_tags_json TEXT NOT NULL DEFAULT '[]',
  crm_notes_json TEXT NOT NULL DEFAULT '[]',
  crm_sales TEXT NOT NULL DEFAULT '',
  is_demo INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS matches (
  id INTEGER PRIMARY KEY,
  day INTEGER NOT NULL,
  seq INTEGER NOT NULL,
  match_date TEXT NOT NULL DEFAULT '',
  no TEXT NOT NULL,
  ko TEXT NOT NULL,
  home TEXT NOT NULL,
  away TEXT NOT NULL,
  home_name TEXT NOT NULL DEFAULT '',
  away_name TEXT NOT NULL DEFAULT '',
  league TEXT NOT NULL,
  stage TEXT NOT NULL,
  hcap INTEGER NOT NULL,
  odds_json TEXT NOT NULL,
  meta_json TEXT NOT NULL,
  model_json TEXT NOT NULL,
  gossip_json TEXT NOT NULL,
  ft_home INTEGER NOT NULL DEFAULT 0,
  ft_away INTEGER NOT NULL DEFAULT 0,
  ht_home INTEGER NOT NULL DEFAULT 0,
  ht_away INTEGER NOT NULL DEFAULT 0,
  result_calibrated INTEGER NOT NULL DEFAULT 0,
  llm_generated INTEGER NOT NULL DEFAULT 0,
  settled INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL
);

-- A small, transactional revision lets open browsers notice data changes,
-- including score corrections and reports written within the same millisecond.
CREATE TABLE IF NOT EXISTS calendar_revision (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  revision INTEGER NOT NULL
);
INSERT OR IGNORE INTO calendar_revision VALUES(1, 0);
CREATE TRIGGER IF NOT EXISTS calendar_insert AFTER INSERT ON matches BEGIN
  UPDATE calendar_revision SET revision=revision+1 WHERE id=1;
END;
CREATE TRIGGER IF NOT EXISTS calendar_update AFTER UPDATE ON matches BEGIN
  UPDATE calendar_revision SET revision=revision+1 WHERE id=1;
END;
CREATE TRIGGER IF NOT EXISTS calendar_delete AFTER DELETE ON matches BEGIN
  UPDATE calendar_revision SET revision=revision+1 WHERE id=1;
END;

CREATE TABLE IF NOT EXISTS sp_snapshots (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  match_id INTEGER NOT NULL,
  play TEXT NOT NULL DEFAULT 'spf',
  stage_label TEXT NOT NULL,
  sp_home REAL NOT NULL,
  sp_draw REAL NOT NULL,
  sp_away REAL NOT NULL,
  captured_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sp_snapshots_match ON sp_snapshots(match_id, play, captured_at);

CREATE TABLE IF NOT EXISTS bets (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  epoch INTEGER NOT NULL,
  day INTEGER NOT NULL,
  kind TEXT NOT NULL DEFAULT 'plan',
  legs_json TEXT NOT NULL,
  notes_json TEXT NOT NULL,
  passes_json TEXT NOT NULL,
  multiple INTEGER NOT NULL,
  note_count INTEGER NOT NULL,
  stake REAL NOT NULL,
  max_prize REAL NOT NULL,
  odds REAL NOT NULL,
  mode TEXT NOT NULL,
  is_priority INTEGER NOT NULL DEFAULT 0,
  pass_order_id TEXT,
  plan_source TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending',
  payout REAL NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  settled_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_bets_user ON bets(user_id, epoch, deleted);

CREATE TABLE IF NOT EXISTS plans (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  bet_id TEXT NOT NULL DEFAULT '',
  epoch INTEGER NOT NULL,
  day INTEGER NOT NULL,
  legs_json TEXT NOT NULL,
  passes_json TEXT NOT NULL,
  multiple INTEGER NOT NULL,
  note_count INTEGER NOT NULL,
  stake REAL NOT NULL,
  max_prize REAL NOT NULL,
  is_priority INTEGER NOT NULL DEFAULT 0,
  deleted INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_plans_user ON plans(user_id, deleted);

CREATE TABLE IF NOT EXISTS packages (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  cycle_type TEXT NOT NULL DEFAULT 'day',
  price REAL NOT NULL,
  original_price REAL NOT NULL DEFAULT 0,
  valid_days INTEGER NOT NULL DEFAULT 1,
  points INTEGER NOT NULL DEFAULT 0,
  tier_id TEXT NOT NULL DEFAULT '',
  eval_credits INTEGER NOT NULL DEFAULT 0,
  badge TEXT NOT NULL DEFAULT '',
  features_json TEXT NOT NULL DEFAULT '[]',
  enabled INTEGER NOT NULL DEFAULT 1,
  sort_order INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  user_name TEXT NOT NULL,
  order_type TEXT NOT NULL,
  unlock_date TEXT NOT NULL DEFAULT '',
  unlock_cost INTEGER NOT NULL DEFAULT 0,
  package_id TEXT NOT NULL DEFAULT '',
  package_name TEXT NOT NULL DEFAULT '',
  valid_days INTEGER NOT NULL DEFAULT 0,
  tier_id TEXT NOT NULL DEFAULT '',
  eval_credits INTEGER NOT NULL DEFAULT 0,
  provider TEXT NOT NULL,
  channel TEXT NOT NULL,
  amount REAL NOT NULL,
  points INTEGER NOT NULL DEFAULT 0,
  seq INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'pending',
  callback_raw TEXT NOT NULL DEFAULT '',
  paid_at INTEGER NOT NULL DEFAULT 0,
  processed_at INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_orders_user ON orders(user_id, created_at);

CREATE TABLE IF NOT EXISTS point_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id TEXT NOT NULL,
  service_date TEXT NOT NULL DEFAULT '',
  pass_order_id TEXT NOT NULL DEFAULT '',
  label TEXT NOT NULL,
  delta INTEGER NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_point_logs_user ON point_logs(user_id, created_at);

CREATE TABLE IF NOT EXISTS snapshots (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id TEXT NOT NULL,
  epoch INTEGER NOT NULL,
  label TEXT NOT NULL,
  initial_balance REAL NOT NULL,
  net_balance REAL NOT NULL,
  ret REAL NOT NULL,
  dd REAL NOT NULL,
  bets_count INTEGER NOT NULL,
  hits_count INTEGER NOT NULL,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_snapshots_user ON snapshots(user_id, created_at);

CREATE TABLE IF NOT EXISTS system_config (
  key TEXT PRIMARY KEY,
  value_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS notifications (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id TEXT NOT NULL DEFAULT '',
  tag TEXT NOT NULL,
  title TEXT NOT NULL,
  body TEXT NOT NULL,
  match_id INTEGER NOT NULL DEFAULT -1,
  is_read INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notifications_user ON notifications(user_id, created_at);

-- Record the provider and line at capture. Existing snapshots without a
-- verifiable source or handicap remain unattributed.
CREATE TABLE IF NOT EXISTS archive_sp (
 snapshot_id INTEGER PRIMARY KEY REFERENCES sp_snapshots(id) ON DELETE CASCADE,
 source TEXT NOT NULL, hcap INTEGER
);
CREATE TRIGGER IF NOT EXISTS archive_capture AFTER INSERT ON sp_snapshots
 WHEN NEW.play IN ('spf','rq') BEGIN
 INSERT INTO archive_sp(snapshot_id,source,hcap)
 SELECT NEW.id,coalesce(nullif(json_extract(meta_json,'$.quoteSources.'||NEW.play),''),json_extract(meta_json,'$.source')),CASE WHEN NEW.play='rq' THEN hcap END
 FROM matches WHERE id=NEW.match_id AND coalesce(nullif(json_extract(meta_json,'$.quoteSources.'||NEW.play),''),json_extract(meta_json,'$.source'))<>''
 AND json_extract(meta_json,'$.quotedPlays.'||NEW.play)=1;
END;
CREATE TABLE IF NOT EXISTS archive_results (
 id INTEGER PRIMARY KEY, match_id INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
 at INTEGER NOT NULL, old_ft TEXT NOT NULL, old_ht TEXT NOT NULL, ft TEXT NOT NULL, ht TEXT NOT NULL, reason TEXT NOT NULL
);
-- Match a retried confirmation to its original receipt, including after
-- cancellation. A new intentional order receives a new confirmation ID.
CREATE TABLE IF NOT EXISTS plan_confirmations (
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE, request_id TEXT NOT NULL,
 bet_id TEXT NOT NULL REFERENCES bets(id) ON DELETE CASCADE, PRIMARY KEY(user_id,request_id)
);
CREATE TABLE IF NOT EXISTS archive_saved (
 bet_id TEXT NOT NULL REFERENCES bets(id) ON DELETE CASCADE,
 match_id INTEGER NOT NULL REFERENCES matches(id), version INTEGER NOT NULL,
 PRIMARY KEY (bet_id,match_id)
);
CREATE TABLE IF NOT EXISTS match_follows (
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 match_id INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
 created_at INTEGER NOT NULL, PRIMARY KEY(match_id,user_id)
);
CREATE TABLE IF NOT EXISTS muted_plan_alerts (
 user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE IF NOT EXISTS notification_links (
 notification_id INTEGER PRIMARY KEY REFERENCES notifications(id) ON DELETE CASCADE,
 version INTEGER NOT NULL, source TEXT NOT NULL, plans_json TEXT NOT NULL
);
-- Public notices share one row, but readers do not share a read receipt.
CREATE TABLE IF NOT EXISTS notification_reads (
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 notification_id INTEGER NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
 PRIMARY KEY (user_id,notification_id)
);

CREATE TABLE IF NOT EXISTS sms_codes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  phone TEXT NOT NULL,
  code TEXT NOT NULL,
  expires_at INTEGER NOT NULL,
  failed_attempts INTEGER NOT NULL DEFAULT 0,
  used INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sms_codes_phone ON sms_codes(phone, created_at);

CREATE TABLE IF NOT EXISTS membership_tiers (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  badge_color TEXT NOT NULL DEFAULT '#38bdf8',
  description TEXT NOT NULL DEFAULT '',
  daily_eval_quota INTEGER NOT NULL DEFAULT 1,
  perms_json TEXT NOT NULL DEFAULT '{}',
  is_default INTEGER NOT NULL DEFAULT 0,
  sort_order INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS plan_evaluations (
  id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  match_date TEXT NOT NULL DEFAULT '',
  legs_json TEXT NOT NULL,
  passes_json TEXT NOT NULL,
  multiple INTEGER NOT NULL,
  stake REAL NOT NULL,
  metrics_json TEXT NOT NULL,
  diagnosis_json TEXT NOT NULL,
  quota_source TEXT NOT NULL DEFAULT 'free',
  provider TEXT NOT NULL DEFAULT 'quant',
  created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_plan_evals_user ON plan_evaluations(user_id, created_at);

CREATE TABLE IF NOT EXISTS intel_sources (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  source_type TEXT NOT NULL,
  value TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '',
  enabled INTEGER NOT NULL DEFAULT 1,
  sort_order INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS match_live_intel (
  match_id INTEGER NOT NULL,
  cache_date TEXT NOT NULL,
  provider TEXT NOT NULL DEFAULT '',
  summary TEXT NOT NULL DEFAULT '',
  home_status TEXT NOT NULL DEFAULT '',
  away_status TEXT NOT NULL DEFAULT '',
  injuries_json TEXT NOT NULL DEFAULT '[]',
  highlights_json TEXT NOT NULL DEFAULT '[]',
  citations_json TEXT NOT NULL DEFAULT '[]',
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (match_id, cache_date)
);

-- Self-owned sports database (ESPN web API + API-Football free tier + 500.com)
CREATE TABLE IF NOT EXISTS sports_leagues (
  slug TEXT PRIMARY KEY,
  name_cn TEXT NOT NULL DEFAULT '',
  name_en TEXT NOT NULL DEFAULT '',
  season TEXT NOT NULL DEFAULT '',
  api_football_id INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sports_teams (
  espn_id TEXT PRIMARY KEY,
  league_slug TEXT NOT NULL,
  name_en TEXT NOT NULL,
  short_name_en TEXT NOT NULL DEFAULT '',
  name_cn TEXT NOT NULL DEFAULT '',
  abbreviation TEXT NOT NULL DEFAULT '',
  logo_url TEXT NOT NULL DEFAULT '',
  color_hex TEXT NOT NULL DEFAULT '',
  alt_color_hex TEXT NOT NULL DEFAULT '',
  elo REAL NOT NULL DEFAULT 1660,
  updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_sports_teams_league ON sports_teams(league_slug);

CREATE TABLE IF NOT EXISTS sports_team_leagues (
  espn_team_id TEXT NOT NULL,
  league_slug TEXT NOT NULL,
  season TEXT NOT NULL,
  PRIMARY KEY (league_slug, season, espn_team_id)
);

CREATE TABLE IF NOT EXISTS sports_team_aliases (
  alias_norm TEXT NOT NULL,
  league_cn TEXT NOT NULL DEFAULT '',
  espn_id TEXT NOT NULL,
  league_slug TEXT NOT NULL,
  api_football_id INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (alias_norm, league_cn)
);

CREATE TABLE IF NOT EXISTS sports_standings (
  league_slug TEXT NOT NULL,
  season TEXT NOT NULL DEFAULT '',
  espn_team_id TEXT NOT NULL,
  group_name TEXT NOT NULL DEFAULT '',
  rank INTEGER NOT NULL DEFAULT 0,
  rank_change INTEGER NOT NULL DEFAULT 0,
  played INTEGER NOT NULL DEFAULT 0,
  wins INTEGER NOT NULL DEFAULT 0,
  draws INTEGER NOT NULL DEFAULT 0,
  losses INTEGER NOT NULL DEFAULT 0,
  gf INTEGER NOT NULL DEFAULT 0,
  ga INTEGER NOT NULL DEFAULT 0,
  gd INTEGER NOT NULL DEFAULT 0,
  points INTEGER NOT NULL DEFAULT 0,
  note TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (league_slug, season, espn_team_id)
);

CREATE TABLE IF NOT EXISTS sports_team_matches (
  espn_event_id TEXT NOT NULL,
  espn_team_id TEXT NOT NULL,
  league_slug TEXT NOT NULL DEFAULT '',
  match_date TEXT NOT NULL DEFAULT '',
  kickoff_iso TEXT NOT NULL DEFAULT '',
  is_home INTEGER NOT NULL DEFAULT 1,
  opp_espn_id TEXT NOT NULL DEFAULT '',
  opp_name TEXT NOT NULL DEFAULT '',
  goals_for INTEGER NOT NULL DEFAULT 0,
  goals_against INTEGER NOT NULL DEFAULT 0,
  ht_for INTEGER NOT NULL DEFAULT -1,
  ht_against INTEGER NOT NULL DEFAULT -1,
  result TEXT NOT NULL DEFAULT '', -- W | D | L
  completed INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (espn_event_id, espn_team_id)
);
CREATE INDEX IF NOT EXISTS idx_sports_team_matches_team ON sports_team_matches(espn_team_id, completed, match_date);

CREATE TABLE IF NOT EXISTS sports_h2h (
  pair_key TEXT NOT NULL, -- sorted espn_id pair "a:b"
  event_key TEXT NOT NULL,
  match_date TEXT NOT NULL,
  comp TEXT NOT NULL DEFAULT '',
  home_name TEXT NOT NULL,
  away_name TEXT NOT NULL,
  ft_home INTEGER NOT NULL DEFAULT 0,
  ft_away INTEGER NOT NULL DEFAULT 0,
  ht_home INTEGER NOT NULL DEFAULT -1,
  ht_away INTEGER NOT NULL DEFAULT -1,
  source TEXT NOT NULL DEFAULT 'espn',
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (pair_key, event_key)
);

CREATE TABLE IF NOT EXISTS sports_injuries (
  match_id INTEGER NOT NULL,
  team_side TEXT NOT NULL, -- home | away
  player_name TEXT NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT 'apifootball',
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (match_id, team_side, player_name)
);

CREATE TABLE IF NOT EXISTS sports_lineups (
  match_id INTEGER PRIMARY KEY,
  home_formation TEXT NOT NULL DEFAULT '',
  away_formation TEXT NOT NULL DEFAULT '',
  home_xi_json TEXT NOT NULL DEFAULT '[]',
  away_xi_json TEXT NOT NULL DEFAULT '[]',
  home_leaders_json TEXT NOT NULL DEFAULT '[]',
  away_leaders_json TEXT NOT NULL DEFAULT '[]',
  home_source TEXT NOT NULL DEFAULT '',
  away_source TEXT NOT NULL DEFAULT '',
  home_confirmed INTEGER NOT NULL DEFAULT 0,
  away_confirmed INTEGER NOT NULL DEFAULT 0,
  confirmed INTEGER NOT NULL DEFAULT 0,
  source TEXT NOT NULL DEFAULT 'espn',
  updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sports_sync_state (
  key TEXT PRIMARY KEY,
  value_json TEXT NOT NULL DEFAULT '{}',
  updated_at INTEGER NOT NULL DEFAULT 0
);

-- Long-form card article cache (on-demand + background pre-gen for 4-card "阅读全文")
CREATE TABLE IF NOT EXISTS match_card_articles (
  match_id INTEGER NOT NULL,
  card_key TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  paragraphs_json TEXT NOT NULL DEFAULT '[]',
  model TEXT NOT NULL DEFAULT '',
  updated_at INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (match_id, card_key)
);

-- Shadow calibration/backtest snapshots (never alters live recommendations; used for out-of-sample Brier/log-loss)
CREATE TABLE IF NOT EXISTS model_eval_snapshots (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  match_id INTEGER NOT NULL,
  captured_at INTEGER NOT NULL,
  source TEXT NOT NULL DEFAULT '',
  spf_odds_json TEXT NOT NULL DEFAULT '[]',
  market_probs_json TEXT NOT NULL DEFAULT '[]',
  model_probs_json TEXT NOT NULL DEFAULT '[]',
  features_json TEXT NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_model_eval_snapshots_match ON model_eval_snapshots(match_id, captured_at);

-- Legacy six-hour snapshots above have no common cutoff or version. Start paired
-- comparisons prospectively, keeping one last eligible observation per window.
CREATE TABLE IF NOT EXISTS forecast_trials (
  match_id INTEGER NOT NULL, slot TEXT NOT NULL, fixture_date TEXT NOT NULL,
  kickoff TEXT NOT NULL, deadline INTEGER NOT NULL, captured_at INTEGER NOT NULL,
  input_json TEXT NOT NULL, forecasts_json TEXT NOT NULL, served TEXT NOT NULL,
  outcome INTEGER, scored_at INTEGER, scores_json TEXT,
  PRIMARY KEY(match_id,slot)
);
CREATE INDEX IF NOT EXISTS ix_forecast_slot ON forecast_trials(slot,scored_at);
CREATE TABLE IF NOT EXISTS forecast_switches (
  seq INTEGER PRIMARY KEY, at INTEGER NOT NULL, operator TEXT NOT NULL,
  old_model TEXT NOT NULL, new_model TEXT NOT NULL, reason TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS forecast_fits (
  slot TEXT PRIMARY KEY, trained_at INTEGER NOT NULL, last_score INTEGER NOT NULL,
  samples INTEGER NOT NULL, model_json TEXT NOT NULL
);

-- Independent assessments precede the market-aware edition. The optional
-- probability vector stays private for out-of-sample evaluation.
CREATE TABLE IF NOT EXISTS football_readings (
 match_id INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
 read_at INTEGER NOT NULL, model TEXT NOT NULL, facts TEXT NOT NULL, reading_json TEXT NOT NULL,
 PRIMARY KEY(match_id,read_at)
);

-- Published pre-match editions, with the original copy and its evidence.
CREATE TABLE IF NOT EXISTS match_report_history (
  match_id INTEGER NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
  published_at INTEGER NOT NULL,
  report_json TEXT NOT NULL,
  PRIMARY KEY (match_id, published_at)
);

-- Per-account published decisions. Preserve the offered quote and permissions,
-- including abstentions. Never reconstruct these from a later calendar.
CREATE TABLE IF NOT EXISTS daily_decisions (
 id INTEGER PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 fixture_date TEXT NOT NULL, as_of INTEGER NOT NULL, cutoff INTEGER NOT NULL,
 decision_json TEXT NOT NULL, market_json TEXT NOT NULL, comparison_json TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS ix_daily_history ON daily_decisions(user_id,fixture_date,id);
