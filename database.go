package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Schema changes run once under a transaction-scoped migration lock. No lock
// is held during service. A legacy writer must be stopped before migration.
const schemaV1 = `
CREATE TABLE synaxis_schema(version integer PRIMARY KEY, board_revision text NOT NULL);
INSERT INTO synaxis_schema VALUES(1,'initial');
CREATE TABLE synaxis_sessions(client text, id text, position integer NOT NULL, payload json NOT NULL, PRIMARY KEY(client,id));
CREATE TABLE synaxis_tasks(id text PRIMARY KEY,position integer NOT NULL,payload json NOT NULL);
CREATE TABLE synaxis_projects(id text PRIMARY KEY,position integer NOT NULL,payload json NOT NULL);
CREATE TABLE synaxis_commands(client text, instance text NOT NULL, seq bigint, payload json NOT NULL, PRIMARY KEY(client,seq));
CREATE UNLOGGED TABLE synaxis_clients(name text PRIMARY KEY,seen timestamptz NOT NULL,frame bytea NOT NULL);
CREATE INDEX synaxis_alerts ON synaxis_sessions((payload->>'Alert')) WHERE payload->>'Alert'='pending';
CREATE INDEX synaxis_seen ON synaxis_clients(seen);
`

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(1937337953,1)"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS synaxis_host_minutes(client text, stamp timestamptz, cpu double precision, ram double precision, gpu integer, PRIMARY KEY(client,stamp));
 CREATE INDEX IF NOT EXISTS synaxis_host_expiry ON synaxis_host_minutes(stamp);
 CREATE TABLE IF NOT EXISTS synaxis_files(project text PRIMARY KEY,payload bytea NOT NULL);
 CREATE TABLE IF NOT EXISTS synaxis_access(singleton boolean PRIMARY KEY CHECK(singleton),payload bytea NOT NULL);
 INSERT INTO synaxis_access VALUES(true,'[]') ON CONFLICT DO NOTHING;
 CREATE TABLE IF NOT EXISTS synaxis_webpush(singleton boolean PRIMARY KEY CHECK(singleton),payload bytea NOT NULL);
 CREATE TABLE IF NOT EXISTS synaxis_pairings(singleton boolean PRIMARY KEY CHECK(singleton),payload bytea NOT NULL);
 INSERT INTO synaxis_pairings VALUES(true,'[]') ON CONFLICT DO NOTHING;
 CREATE TABLE IF NOT EXISTS synaxis_operator(singleton boolean PRIMARY KEY CHECK(singleton), account bytea, protected boolean NOT NULL);
 CREATE TABLE IF NOT EXISTS synaxis_rollout(id integer PRIMARY KEY, payload json NOT NULL);
 CREATE UNLOGGED TABLE IF NOT EXISTS synaxis_logins(digest bytea PRIMARY KEY, expires timestamptz NOT NULL);
 ALTER TABLE synaxis_logins ADD COLUMN IF NOT EXISTS mobile bytea;
 ALTER TABLE synaxis_logins ADD COLUMN IF NOT EXISTS phone bytea, ADD COLUMN IF NOT EXISTS phone_until timestamptz;
 CREATE UNIQUE INDEX IF NOT EXISTS synaxis_phone_grant ON synaxis_logins(phone) WHERE phone IS NOT NULL`); err != nil {
		return err
	}
	var current, legacy bool
	if err = tx.QueryRowContext(ctx, "SELECT to_regclass('synaxis_schema') IS NOT NULL,to_regclass('synaxis_state') IS NOT NULL").Scan(&current, &legacy); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO synaxis_operator(singleton,protected) VALUES(true,$1) ON CONFLICT DO NOTHING", current || legacy); err != nil {
		return err
	}
	if current {
		var version int
		if err = tx.QueryRowContext(ctx, "SELECT version FROM synaxis_schema").Scan(&version); err != nil {
			return err
		}
		if version != 1 {
			return errors.New("unsupported or mixed schema")
		}
		return tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, schemaV1); err != nil {
		return err
	}
	if legacy {
		rows, err := tx.QueryContext(ctx, "SELECT name,payload FROM synaxis_state")
		if err != nil {
			return err
		}
		data := map[string]json.RawMessage{}
		for rows.Next() {
			var key string
			var raw []byte
			if err = rows.Scan(&key, &raw); err != nil {
				rows.Close()
				return err
			}
			data[key] = raw
		}
		if err = rows.Err(); err != nil {
			return err
		}
		store := clusterStore{tx: tx}
		now := time.Now().UTC()
		h := history{store: &store}
		for key, raw := range data {
			if rest, ok := strings.CutPrefix(key, "metrics/"); ok {
				client, _, _ := strings.Cut(rest, "/")
				var samples []hostSample
				if err = json.Unmarshal(raw, &samples); err != nil {
					return err
				}
				for _, sample := range samples {
					if sample.Stamp.After(now) || sample.Stamp.Before(now.Add(-24*time.Hour).Truncate(time.Minute)) {
						continue
					}
					if err = h.recordHost(client, sample, sample.Stamp); err != nil {
						return err
					}
				}
				continue
			}
			if key == "access" {
				if _, err = tx.ExecContext(ctx, "UPDATE synaxis_access SET payload=$1 WHERE singleton", []byte(raw)); err != nil {
					return err
				}
				continue
			}
			if key == "webpush" {
				if _, err = tx.ExecContext(ctx, "INSERT INTO synaxis_webpush VALUES(true,$1)", []byte(raw)); err != nil {
					return err
				}
				continue
			}
			if key == "pairings" {
				if _, err = tx.ExecContext(ctx, "UPDATE synaxis_pairings SET payload=$1 WHERE singleton", []byte(raw)); err != nil {
					return err
				}
				continue
			}
			if key == "operator" {
				if _, err = tx.ExecContext(ctx, "UPDATE synaxis_operator SET account=$1 WHERE singleton", []byte(raw)); err != nil {
					return err
				}
				continue
			}
			if err = store.save(key, raw); err != nil {
				return err
			}
		}
		// Keep a rollback copy. Block pre-migration binaries from silently
		// initializing a second source of truth under the legacy table name.
		if _, err = tx.ExecContext(ctx, "ALTER TABLE synaxis_state RENAME TO synaxis_legacy_v0"); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "CREATE VIEW synaxis_state AS SELECT version FROM synaxis_schema"); err != nil {
		return err
	}
	return tx.Commit()
}

type clusterStore struct {
	pressure *pressureEvent
	tx       *sql.Tx
	err      error
	changed  bool
}

// The existing domain handlers supply ordered collections. Only insert,
// change or delete individual rows that differ. The revision update fences
// concurrent workflow decisions even when they touch different tasks.
func (s *clusterStore) save(key string, value any) (err error) {
	if s.err != nil {
		return s.err
	}
	defer func() {
		if err != nil {
			s.err = err
		}
	}()
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	s.changed = true
	switch {
	case strings.HasPrefix(key, "files/"):
		_, err = s.tx.Exec("INSERT INTO synaxis_files(project,payload) VALUES($1,$2)", strings.TrimPrefix(key, "files/"), raw)
	case key == "projects" || key == "tasks":
		if _, err = s.tx.Exec("UPDATE synaxis_schema SET board_revision=$1", rand.Text()); err != nil {
			return err
		}
		table := "synaxis_" + key
		_, err = s.tx.Exec(fmt.Sprintf(`WITH items AS (
 SELECT elem->>'ID' AS id,ord,elem FROM json_array_elements(NULLIF($1,'null')::json) WITH ORDINALITY a(elem,ord)
 ), removed AS (DELETE FROM %[1]s WHERE id NOT IN (SELECT id FROM items))
 INSERT INTO %[1]s SELECT id,ord,elem FROM items
 ON CONFLICT(id) DO UPDATE SET position=excluded.position,payload=excluded.payload
 WHERE (%[1]s.position,%[1]s.payload::text) IS DISTINCT FROM (excluded.position,excluded.payload::text)`, table), string(raw))
	case strings.HasPrefix(key, "history/"):
		_, err = s.tx.Exec(`WITH items AS (
 SELECT elem->>'ID' AS id,ord,elem FROM json_array_elements(NULLIF($2,'null')::json) WITH ORDINALITY a(elem,ord)
 ), removed AS (DELETE FROM synaxis_sessions WHERE client=$1 AND id NOT IN (SELECT id FROM items))
 INSERT INTO synaxis_sessions SELECT $1,id,ord,elem FROM items
 ON CONFLICT(client,id) DO UPDATE SET position=excluded.position,payload=excluded.payload
 WHERE (synaxis_sessions.position,synaxis_sessions.payload::text) IS DISTINCT FROM (excluded.position,excluded.payload::text)`, strings.TrimPrefix(key, "history/"), string(raw))
	case strings.HasPrefix(key, "outbox/"):
		name := strings.TrimPrefix(key, "outbox/")
		if err = (&history{}).loadOutbox(name, raw); err != nil {
			return err
		}
		_, err = s.tx.Exec(`WITH items AS (
 SELECT (elem->>'Seq')::bigint AS seq,elem FROM json_array_elements(NULLIF(($2::json->'Commands')::text,'null')::json) elem
 ), removed AS (DELETE FROM synaxis_commands WHERE client=$1 AND seq NOT IN (SELECT seq FROM items))
 INSERT INTO synaxis_commands SELECT $1,$2::json->>'Instance',seq,elem FROM items
 ON CONFLICT(client,seq) DO UPDATE SET instance=excluded.instance,payload=excluded.payload
 WHERE (synaxis_commands.instance,synaxis_commands.payload::text) IS DISTINCT FROM (excluded.instance,excluded.payload::text)`, name, string(raw))
	default:
		return fmt.Errorf("unsupported state key %q", key)
	}
	return err
}

func (s *clusterStore) load(keys, mcp map[string]string, client string, boardNeeded bool) (*history, *board, error) {
	h := &history{rows: map[string][]record{}, store: s}
	b := &board{keys: mcp, store: s, history: h}
	if boardNeeded {
		var tasks, projects []byte
		err := s.tx.QueryRow(`SELECT board_revision,
 (SELECT json_agg(payload ORDER BY position) FROM synaxis_tasks),
 (SELECT json_agg(payload ORDER BY position) FROM synaxis_projects) FROM synaxis_schema`).Scan(&b.revision, &tasks, &projects)
		if err != nil {
			return nil, nil, err
		}
		if tasks != nil {
			if err = json.Unmarshal(tasks, &b.tasks); err != nil {
				return nil, nil, err
			}
		}
		if projects != nil {
			if err = json.Unmarshal(projects, &b.projects); err != nil {
				return nil, nil, err
			}
		}
	}
	// A waiting retry must include retained costs from every project participant.
	for _, t := range b.tasks {
		if t.To == client && t.StageRetry != nil && t.Status == "waiting" && t.Workflow != nil && t.Workflow.ProjectID != "" {
			client = ""
			break
		}
	}
	rows, err := s.tx.Query(`SELECT client,false,json_agg(payload ORDER BY position) FROM synaxis_sessions WHERE $1='' OR client=$1 GROUP BY client
 UNION ALL SELECT client,true,json_build_object('Instance',instance,'Commands',json_agg(payload ORDER BY seq)) FROM synaxis_commands WHERE $1='' OR client=$1 GROUP BY client,instance`, client)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var queue bool
		var raw []byte
		if err = rows.Scan(&name, &queue, &raw); err != nil {
			return nil, nil, err
		}
		if keys[name] == "" {
			continue
		}
		if queue {
			err = h.loadOutbox(name, raw)
		} else {
			var records []record
			err = json.Unmarshal(raw, &records)
			h.rows[name] = records
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return h, b, rows.Err()
}
