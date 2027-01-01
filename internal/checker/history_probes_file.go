package checker

import (
	"cmp"
	"context"
	"database/sql"
	"maps"
	"math"
	"time"
)

const (
	probeBlock          = int64(10 * time.Minute / time.Millisecond)
	beginningOfBlock    = int64(time.Minute / time.Millisecond)
	freedForHealth      = 500
	costOfADeletionStep = 10
)

const probesSchema = `
CREATE TABLE probes (
	target   INTEGER NOT NULL REFERENCES targets (id),
	at       INTEGER NOT NULL,
	repeat   INTEGER NOT NULL,
	result   TEXT NOT NULL,
	status   INTEGER,
	duration INTEGER NOT NULL,
	failed   INTEGER NOT NULL,
	PRIMARY KEY (target, at, repeat)
) STRICT, WITHOUT ROWID;
CREATE TABLE kept (
	target  INTEGER NOT NULL REFERENCES targets (id),
	started INTEGER NOT NULL,
	ended   INTEGER NOT NULL CHECK (started < ended),
	PRIMARY KEY (target, started)
) STRICT, WITHOUT ROWID;
`

func (f *historyFile) hasProbes() bool {
	return f.version != versionWithoutProbes
}

func (f *historyFile) writeProbes(parts []probePart, idOf func(target int) (int64, error)) error {
	if len(parts) == 0 {
		return nil
	}
	insert, err := f.conn.PrepareContext(context.Background(),
		`INSERT INTO probes (target, at, repeat, result, status, duration, failed)
			SELECT :target, :at, COALESCE(MAX(repeat) + 1, 0), :result, :status, :duration, :failed
				FROM probes WHERE target = :target AND at = :at`)
	if err != nil {
		return err
	}
	defer insert.Close()
	for _, part := range parts {
		for _, p := range part.probes {
			id, err := idOf(p.target)
			if err != nil {
				return err
			}
			if _, err := insert.ExecContext(context.Background(),
				sql.Named("target", id), sql.Named("at", p.at), sql.Named("result", p.result),
				sql.Named("status", p.status), sql.Named("duration", p.duration), sql.Named("failed", p.failed)); err != nil {
				return err
			}
		}
		if part.from >= part.to {
			continue
		}
		for target := range f.targets {
			id, err := idOf(target)
			if err != nil {
				return err
			}
			if err := f.extendKept(id, part.span); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *historyFile) extendKept(id int64, added span) error {
	result, err := f.conn.ExecContext(context.Background(),
		`UPDATE kept SET ended = MAX(ended, :to) WHERE target = :target AND ended >= :from
			AND started = (SELECT MAX(started) FROM kept WHERE target = :target AND started <= :from)`,
		sql.Named("target", id), sql.Named("from", added.from), sql.Named("to", added.to))
	if err != nil {
		return err
	}
	if extended, err := result.RowsAffected(); err != nil || extended > 0 {
		return err
	}
	return f.run("INSERT INTO kept (target, started, ended) VALUES (?, ?, ?)", id, added.from, added.to)
}

func (f *historyFile) targetIDs() ([]int64, error) {
	var ids []int64
	rows, err := f.conn.QueryContext(context.Background(), "SELECT id FROM targets ORDER BY id")
	err = eachRow(rows, err, func() error {
		var id int64
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	})
	return ids, err
}

func (f *historyFile) removeProbes(id int64, removed span) error {
	for _, statement := range []string{
		`DELETE FROM probes WHERE target = :target AND at >= :from AND at < :to`,
		`INSERT INTO kept (target, started, ended)
			SELECT target, :to, ended FROM kept WHERE target = :target AND started < :from AND ended > :to`,
		`UPDATE kept SET started = :to WHERE target = :target AND started >= :from AND started < :to AND ended > :to`,
		`UPDATE kept SET ended = :from WHERE target = :target AND started < :from AND ended > :from`,
		`DELETE FROM kept WHERE target = :target AND started >= :from AND started < :to`,
	} {
		if err := f.run(statement, sql.Named("target", id), sql.Named("from", removed.from), sql.Named("to", removed.to)); err != nil {
			return err
		}
	}
	return nil
}

func (f *historyFile) removeAllProbes(removed span) error {
	ids, err := f.targetIDs()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := f.removeProbes(id, removed); err != nil {
			return err
		}
	}
	return nil
}

func (f *historyFile) oldestProbes(id int64) (sql.NullInt64, error) {
	var at, started sql.NullInt64
	err := f.conn.QueryRowContext(context.Background(),
		`SELECT (SELECT MIN(at) FROM probes WHERE target = :target), (SELECT MIN(started) FROM kept WHERE target = :target)`,
		sql.Named("target", id)).Scan(&at, &started)
	if !at.Valid || started.Valid && started.Int64 < at.Int64 {
		at = started
	}
	return at, err
}

func (f *historyFile) probesAt(at int64) (int64, error) {
	if !f.hasProbes() {
		return 0, nil
	}
	return number(f.conn, "SELECT COALESCE(SUM((SELECT COUNT(*) FROM probes WHERE target = targets.id AND at = ?)), 0) FROM targets", at)
}

func (f *historyFile) firstProbe(id int64) (sql.NullInt64, error) {
	var at sql.NullInt64
	err := f.conn.QueryRowContext(context.Background(), "SELECT MIN(at) FROM probes WHERE target = ?", id).Scan(&at)
	return at, err
}

func (f *historyFile) removeOldestProbes() (removed bool, err error) {
	if !f.hasProbes() {
		return false, nil
	}
	err = f.inTransaction(func() error {
		ids, err := f.targetIDs()
		if err != nil {
			return err
		}
		first := make(map[int64]int64)
		for _, id := range ids {
			at, err := f.firstProbe(id)
			if err != nil {
				return err
			}
			if at.Valid {
				first[id] = at.Int64
			}
		}
		for room := freedForHealth; room > 0 && len(first) > 0; room -= costOfADeletionStep {
			var oldest int64
			at := int64(math.MaxInt64)
			for id, other := range first {
				if other < at {
					oldest, at = id, other
				}
			}
			from, err := f.oldestProbes(oldest)
			if err != nil {
				return err
			}
			if _, err := f.removeSome(oldest, span{from: from.Int64, to: startOf(at, probeBlock) + probeBlock}, &room); err != nil {
				return err
			}
			removed = true
			next, err := f.firstProbe(oldest)
			if err != nil {
				return err
			}
			if first[oldest] = next.Int64; !next.Valid {
				delete(first, oldest)
			}
		}
		return nil
	})
	return removed && err == nil, err
}

func (f *historyFile) thinAgainFrom(from int64) {
	maps.DeleteFunc(f.thinned, func(_, thinnedTo int64) bool { return from < thinnedTo })
	if from < f.thinnedTo {
		f.thinnedTo = math.MinInt64
	}
}

func (f *historyFile) deleteOldProbes(now int64) (more bool, err error) {
	limit := startOf(now-probeRetention.Milliseconds(), probeBlock)
	if !f.hasProbes() || f.thinnedTo == limit {
		return false, nil
	}
	keptFrom := startOfDay(now) - f.retentionDays*millisecondsPerDay
	thinned := maps.Clone(f.thinned)
	err = f.inTransaction(func() error {
		ids, err := f.targetIDs()
		if err != nil {
			return err
		}
		room := f.deletions.size()
		for _, id := range ids {
			if err := f.thin(id, limit, keptFrom, thinned, &room); err != nil {
				return err
			}
		}
		more = room <= 0
		return nil
	})
	f.deletions.adapt(err)
	if err != nil {
		return false, err
	}
	f.thinned = thinned
	if !more {
		f.thinnedTo = limit
	}
	return more, nil
}

func (f *historyFile) thin(id, limit, keptFrom int64, thinned map[int64]int64, room *int) error {
	oldest, err := f.oldestProbes(id)
	if err != nil || !oldest.Valid {
		return err
	}
	for from := oldest.Int64; from < keptFrom && *room > 0; {
		if from, err = f.removeSome(id, span{from: from, to: keptFrom}, room); err != nil {
			return err
		}
	}

	from, ok := thinned[id]
	if !ok {
		from = startOf(oldest.Int64, probeBlock)
	}
	from = max(from, keptFrom)
	for from < limit && *room > 0 {
		end, next := limit, limit
		var change sql.NullInt64
		if err := f.conn.QueryRowContext(context.Background(),
			"SELECT MIN(started) FROM stretches WHERE target = ? AND started >= ? AND started < ?",
			id, from, limit+beginningOfBlock).Scan(&change); err != nil {
			return err
		}
		if change.Valid {
			block := startOf(change.Int64, probeBlock)
			end, next = block, block+probeBlock
			if change.Int64-block < beginningOfBlock {
				end -= probeBlock
			}
		}
		if end > from {
			next = min(end, limit)
			if next, err = f.removeSome(id, span{from: from, to: next}, room); err != nil {
				return err
			}
		}
		from = next
		*room -= costOfADeletionStep
	}
	thinned[id] = from
	return nil
}

func (f *historyFile) removeSome(id int64, removed span, room *int) (int64, error) {
	var next sql.NullInt64
	count, err := f.conn.QueryContext(context.Background(),
		"SELECT at FROM probes WHERE target = ? AND at >= ? AND at < ? ORDER BY at LIMIT 1 OFFSET ?",
		id, removed.from, removed.to, *room)
	err = eachRow(count, err, func() error { return count.Scan(&next) })
	if err != nil {
		return 0, err
	}
	if next.Valid {
		removed.to = max(next.Int64, removed.from+1)
		*room = 0
	}
	before, err := number(f.conn, "SELECT total_changes()")
	if err != nil {
		return 0, err
	}
	if err := f.removeProbes(id, removed); err != nil {
		return 0, err
	}
	after, err := number(f.conn, "SELECT total_changes()")
	*room -= int(after - before)
	return removed.to, err
}

func (f *historyFile) probes(target int, period span, current epoch, goOn func() error) ([]probe, []span, error) {
	if !f.hasProbes() {
		return nil, nil, nil
	}
	saved := int64(math.MaxInt64)
	switch {
	case f.epoch != current:
		saved = current.from
		if current.continues {
			saved++
		}
	case !f.nothingLater:
		saved = f.replacedTo
	}
	period.to = min(period.to, saved)

	var kept []span
	name := f.targets[target].Name
	rows, err := f.conn.QueryContext(context.Background(),
		`SELECT started, ended FROM kept
			WHERE target = (SELECT id FROM targets WHERE name = ?) AND started < ? AND ended > ? ORDER BY started`,
		name, period.to, period.from)
	err = eachRow(rows, err, func() error {
		var s span
		err := rows.Scan(&s.from, &s.to)
		kept = appendSpan(kept, s.within(period))
		return cmp.Or(err, goOn())
	})
	if err != nil {
		return nil, nil, err
	}

	var probes []probe
	rows, err = f.conn.QueryContext(context.Background(),
		`SELECT at, result, status, duration, failed FROM probes
			WHERE target = (SELECT id FROM targets WHERE name = ?) AND at >= ? AND at < ? ORDER BY at, repeat`,
		name, period.from, period.to)
	err = eachRow(rows, err, func() error {
		p := probe{target: target}
		err := rows.Scan(&p.at, &p.result, &p.status, &p.duration, &p.failed)
		probes = append(probes, p)
		return cmp.Or(err, goOn())
	})
	return probes, kept, err
}
