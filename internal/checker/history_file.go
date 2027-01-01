package checker

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mihavo/gct/internal/config"
	"modernc.org/sqlite"
)

const (
	historyApplicationID = 0x67637468
	historyVersion       = 2
	versionWithoutProbes = 1
	historyBusyTimeout   = 500 * time.Millisecond
	sqliteBusy           = 5
	sqliteFull           = 13
	millisecondsPerDay   = int64(24 * time.Hour / time.Millisecond)
	maxRetentionDays     = 1_000_000
)

const historySchema = `
CREATE TABLE targets (
	id   INTEGER PRIMARY KEY,
	name TEXT NOT NULL UNIQUE
) STRICT;
CREATE TABLE runs (
	started INTEGER PRIMARY KEY,
	ended   INTEGER NOT NULL
) STRICT;
CREATE TABLE stretches (
	target  INTEGER NOT NULL REFERENCES targets (id),
	started INTEGER NOT NULL,
	repeat  INTEGER NOT NULL,
	ended   INTEGER NOT NULL,
	health  TEXT NOT NULL,
	result  TEXT NOT NULL,
	PRIMARY KEY (target, started, repeat)
) STRICT, WITHOUT ROWID;
CREATE TABLE latest (
	id       INTEGER PRIMARY KEY CHECK (id = 1),
	recorded INTEGER NOT NULL
) STRICT;
`

var (
	errNotAHistory = errors.New("the file exists and isn't a history of this checker")
	errDamagedRow  = errors.New("the file is damaged: it has a stretch of time that can't be true")
)

type historyFile struct {
	db            *sql.DB
	conn          *sql.Conn
	targets       []config.TargetConfig
	ids           map[int]int64
	retentionDays int64
	keptFrom      int64
	epoch         epoch
	nothingLater  bool
	replacedTo    int64
	repeat        int64
	version       int64
	thinned       map[int64]int64
	thinnedTo     int64
	deletions     batchSize
}

func openHistoryFile(settings config.HistoryConfig, targets []config.TargetConfig) (*historyFile, error) {
	path, err := filepath.Abs(settings.Path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if left := unfinishedWrites(path); len(left) > 0 {
			return nil, fmt.Errorf("the file is missing, but %s is still there", path+left[0])
		}
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, errors.New("the path isn't a regular file")
	case info.Size() > 0:
		if err := checkWithoutTouching(path); err != nil {
			return nil, err
		}
	case slices.Contains(unfinishedWrites(path), "-wal"):
		return nil, fmt.Errorf("the file is empty, but %s is still there", path+"-wal")
	}

	db, conn, err := connect(path, url.Values{"_pragma": {
		fmt.Sprintf("busy_timeout(%d)", historyBusyTimeout.Milliseconds()),
	}})
	if err != nil {
		return nil, err
	}
	f := &historyFile{
		db:            db,
		conn:          conn,
		targets:       targets,
		ids:           make(map[int]int64, len(targets)),
		retentionDays: int64(min(settings.RetentionDays, maxRetentionDays)),
		thinned:       make(map[int64]int64),
		thinnedTo:     math.MinInt64,
	}
	if err := f.prepare(); err != nil {
		f.close()
		return nil, err
	}
	return f, nil
}

func connect(path string, query url.Values) (*sql.DB, *sql.Conn, error) {
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+query.Encode())
	if err != nil {
		return nil, nil, err
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		db.Close()
		return nil, nil, err
	}
	return db, conn, nil
}

func checkWithoutTouching(path string) error {
	query := url.Values{"mode": {"ro"}, "immutable": {"1"}}
	db, conn, err := connect(path, query)
	if err != nil {
		return err
	}
	err = checkIdentity(conn)
	conn.Close()
	db.Close()
	if err != nil {
		return err
	}

	if unfinished := unfinishedWrites(path); len(unfinished) > 0 {
		dir, err := os.MkdirTemp("", "checker-history-")
		if err != nil {
			return fmt.Errorf("checking the file after an unfinished write: %w", err)
		}
		defer os.RemoveAll(dir)
		copied := filepath.Join(dir, "history.db")
		for _, suffix := range append(unfinished, "") {
			if err := copyFile(copied+suffix, path+suffix); err != nil {
				return fmt.Errorf("checking the file after an unfinished write: %w", err)
			}
		}
		path, query = copied, nil
	}

	db, conn, err = connect(path, query)
	if err != nil {
		return err
	}
	defer db.Close()
	defer conn.Close()
	return checkContents(conn)
}

func unfinishedWrites(path string) []string {
	return slices.DeleteFunc([]string{"-journal", "-wal"}, func(suffix string) bool {
		_, err := os.Lstat(path + suffix)
		return errors.Is(err, fs.ErrNotExist)
	})
}

func copyFile(to, from string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

func checkContents(conn *sql.Conn) error {
	pages, err := number(conn, "PRAGMA page_count")
	if err != nil || pages == 0 {
		return err
	}
	if err := checkIdentity(conn); err != nil {
		return err
	}
	var damage string
	if err := conn.QueryRowContext(context.Background(), "PRAGMA integrity_check(1)").Scan(&damage); err != nil {
		return err
	}
	if damage != "ok" {
		return fmt.Errorf("the file is damaged: %s", oneLine(damage))
	}
	version, err := number(conn, "PRAGMA user_version")
	if err != nil {
		return err
	}
	if version != versionWithoutProbes {
		if _, err := number(conn, "SELECT EXISTS (SELECT 1 FROM probes) + EXISTS (SELECT 1 FROM kept)"); err != nil {
			return err
		}
	}
	return checkRows(conn)
}

func checkRows(conn *sql.Conn) error {
	var running []span
	rows, err := conn.QueryContext(context.Background(), "SELECT started, ended FROM runs ORDER BY started")
	err = eachRow(rows, err, func() error {
		var run span
		if err := rows.Scan(&run.from, &run.to); err != nil {
			return err
		}
		if run.from > run.to {
			return errDamagedRow
		}
		running = appendSpan(running, run)
		return nil
	})
	if err != nil {
		return err
	}

	rows, err = conn.QueryContext(context.Background(), "SELECT started, ended, health FROM stretches")
	return eachRow(rows, err, func() error {
		var known span
		var health healthState
		if err := rows.Scan(&known.from, &known.to, &health); err != nil {
			return err
		}
		if known.from > known.to || (health != healthHealthy && health != healthUnhealthy) {
			return errDamagedRow
		}
		after, _ := slices.BinarySearchFunc(running, known.from+1, func(run span, from int64) int {
			return cmp.Compare(run.from, from)
		})
		if known.from < known.to && (after == 0 || running[after-1].to < known.to) {
			return errDamagedRow
		}
		return nil
	})
}

func checkIdentity(conn *sql.Conn) error {
	id, err := number(conn, "PRAGMA application_id")
	if err != nil {
		return err
	}
	if id != historyApplicationID {
		return errNotAHistory
	}
	version, err := number(conn, "PRAGMA user_version")
	if err != nil {
		return err
	}
	if version != historyVersion && version != versionWithoutProbes {
		return fmt.Errorf("the history has version %d, this checker needs version %d", version, historyVersion)
	}
	return nil
}

func number(conn *sql.Conn, query string, args ...any) (int64, error) {
	var value int64
	err := conn.QueryRowContext(context.Background(), query, args...).Scan(&value)
	return value, err
}

func (f *historyFile) prepare() error {
	pages, err := number(f.conn, "PRAGMA page_count")
	if err != nil {
		return err
	}
	if pages == 0 {
		f.version = historyVersion
		return f.inTransaction(func() error {
			return f.run(historySchema + probesSchema + fmt.Sprintf(
				"PRAGMA application_id = %d; PRAGMA user_version = %d;", historyApplicationID, historyVersion))
		})
	}

	if err := checkIdentity(f.conn); err != nil {
		return err
	}
	if f.version, err = number(f.conn, "PRAGMA user_version"); err != nil {
		return err
	}
	return f.checkWritable()
}

func (f *historyFile) checkWritable() error {
	err := f.run("BEGIN IMMEDIATE")
	if err == nil {
		err = f.run(fmt.Sprintf("PRAGMA user_version = %d", f.version))
		_ = f.run("ROLLBACK")
	}
	if isBusy(err) {
		return nil
	}
	return err
}

func isBusy(err error) bool {
	return failedWith(err, sqliteBusy)
}

func failedWith(err error, code int) bool {
	failure, ok := errors.AsType[*sqlite.Error](err)
	return ok && failure.Code()&0xff == code
}

func (f *historyFile) close() {
	f.conn.Close()
	f.db.Close()
}

func (f *historyFile) run(query string, args ...any) error {
	_, err := f.conn.ExecContext(context.Background(), query, args...)
	return err
}

func (f *historyFile) inTransaction(work func() error) error {
	err := f.run("BEGIN IMMEDIATE")
	if err != nil {
		return err
	}
	if err = work(); err == nil {
		err = f.run("COMMIT")
	}
	if err != nil {
		_ = f.run("ROLLBACK")
	}
	return err
}

func (f *historyFile) save(batch historyBatch) (bool, error) {
	onlyProbes := len(batch.closed)+len(batch.open) == 0
	if onlyProbes && (len(batch.probes) == 0 || batch.epoch != f.epoch) {
		return f.nothingLater, nil
	}
	nothingLater, replacedTo, repeat, keptFrom, version := f.nothingLater, f.replacedTo, f.repeat, f.keptFrom, f.version
	ids := make(map[int]int64)
	latest := batch.epoch.from
	for _, stretches := range [][]stretch{batch.closed, batch.open} {
		for _, s := range stretches {
			latest = max(latest, s.to)
		}
	}
	idOf := func(target int) (int64, error) { return f.idOf(target, ids) }
	if batch.deletesOld {
		keptFrom = startOfDay(latest) - f.retentionDays*millisecondsPerDay
	}

	err := f.inTransaction(func() error {
		if len(batch.probes) > 0 && !f.hasProbes() {
			version = historyVersion
			if err := f.run(probesSchema + fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
				return err
			}
		}
		if onlyProbes {
			return f.writeProbes(batch.probes, idOf)
		}
		if batch.epoch != f.epoch {
			var err error
			if nothingLater, err = f.hasNothingAfter(batch.epoch); err != nil {
				return err
			}
			replacedTo, repeat = batch.epoch.from, 0
			if batch.epoch.continues {
				replacedTo++
				repeat, err = number(f.conn, "SELECT COALESCE(MAX(repeat) + 1, 0) FROM stretches WHERE started = ?", batch.epoch.from)
				if err != nil {
					return err
				}
			}
		}
		if !nothingLater {
			replaced := span{from: replacedTo, to: latest + 1}
			if err := f.makeRoom(replaced); err != nil {
				return err
			}
			replacedTo = replaced.to
		}
		for _, stretches := range [][]stretch{batch.closed, batch.open} {
			for _, s := range stretches {
				if err := f.write(s, repeat, idOf); err != nil {
					return err
				}
			}
		}
		if err := f.run("INSERT OR REPLACE INTO latest (id, recorded) VALUES (1, ?)", latest); err != nil {
			return err
		}
		if keptFrom != f.keptFrom {
			if err := f.deleteBefore(keptFrom); err != nil {
				return err
			}
		}
		return f.writeProbes(batch.probes, idOf)
	})
	if err != nil {
		return false, err
	}

	if batch.epoch != f.epoch {
		f.thinAgainFrom(math.MinInt64)
	}
	for _, part := range batch.probes {
		f.thinAgainFrom(part.from)
	}
	f.version = version

	f.epoch, f.nothingLater, f.replacedTo, f.repeat, f.keptFrom = batch.epoch, nothingLater, replacedTo, repeat, keptFrom
	for target, id := range ids {
		f.ids[target] = id
	}
	return nothingLater, nil
}

func (f *historyFile) latest() (sql.NullInt64, error) {
	var at sql.NullInt64
	err := f.conn.QueryRowContext(context.Background(),
		"SELECT MAX(ended) FROM runs WHERE started <= (SELECT recorded FROM latest)").Scan(&at)
	return at, err
}

func (f *historyFile) hasNothingAfter(current epoch) (bool, error) {
	from := current.from
	if current.continues {
		from++
	}
	query := `SELECT EXISTS (SELECT 1 FROM runs WHERE ended > :epoch)
		OR EXISTS (SELECT 1 FROM targets WHERE EXISTS (SELECT 1 FROM stretches WHERE target = targets.id AND started >= :from))`
	if f.hasProbes() {
		query += " OR EXISTS (SELECT 1 FROM targets WHERE EXISTS (SELECT 1 FROM probes WHERE target = targets.id AND at >= :from))"
	}
	later, err := number(f.conn, query, sql.Named("epoch", current.from), sql.Named("from", from))
	return later == 0, err
}

func (f *historyFile) totalsBefore(next epoch) (*historyTotals, error) {
	end, startedBefore := next.from, next.from
	if next.continues {
		startedBefore++
	}
	totals := newHistoryTotals(len(f.targets))
	start := historyStart(end, int(f.retentionDays))
	lastEnd := int64(math.MinInt64)
	add := func(s stretch) {
		s.from, s.to = max(s.from, lastEnd), min(s.to, end)
		if s.from <= s.to {
			totals.add(s, false)
			lastEnd = s.to
		}
	}

	rows, err := f.conn.QueryContext(context.Background(),
		"SELECT started, ended FROM runs WHERE started < ? AND ended >= ? ORDER BY started", startedBefore, start)
	err = eachRow(rows, err, func() error {
		s := stretch{target: runningChecker}
		if err := rows.Scan(&s.from, &s.to); err != nil {
			return err
		}
		add(s)
		return nil
	})
	if err != nil {
		return nil, err
	}

	for i, target := range f.targets {
		lastEnd = math.MinInt64
		rows, err := f.conn.QueryContext(context.Background(),
			`SELECT started, ended, health, result FROM stretches
				WHERE target = (SELECT id FROM targets WHERE name = ?) AND started < ? AND ended >= ? ORDER BY started, repeat`,
			target.Name, startedBefore, start)
		err = eachRow(rows, err, func() error {
			s := stretch{target: i}
			if err := rows.Scan(&s.from, &s.to, &s.health, &s.result); err != nil {
				return err
			}
			add(s)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return totals, nil
}

func eachRow(rows *sql.Rows, err error, read func() error) error {
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(); err != nil {
			return err
		}
	}
	return rows.Err()
}

func startOfDay(at int64) int64 {
	return startOf(at, millisecondsPerDay)
}

func startOf(at, length int64) int64 {
	return at - (at%length+length)%length
}

func (f *historyFile) idOf(target int, added map[int]int64) (int64, error) {
	id, ok := f.ids[target]
	if !ok {
		id, ok = added[target]
	}
	if ok {
		return id, nil
	}
	name := f.targets[target].Name
	if err := f.run("INSERT INTO targets (name) VALUES (?) ON CONFLICT (name) DO NOTHING", name); err != nil {
		return 0, err
	}
	id, err := number(f.conn, "SELECT id FROM targets WHERE name = ?", name)
	if err == nil {
		added[target] = id
	}
	return id, err
}

func (f *historyFile) write(s stretch, repeat int64, idOf func(target int) (int64, error)) error {
	if s.target == runningChecker {
		return f.run(`INSERT INTO runs (started, ended) VALUES (?, ?)
			ON CONFLICT (started) DO UPDATE SET ended = excluded.ended`, s.from, s.to)
	}
	id, err := idOf(s.target)
	if err != nil {
		return err
	}
	return f.run(`INSERT INTO stretches (target, started, repeat, ended, health, result) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (target, started, repeat) DO UPDATE SET ended = excluded.ended, health = excluded.health, result = excluded.result`,
		id, s.from, repeat, s.to, string(s.health), s.result)
}

func (f *historyFile) makeRoom(replaced span) error {
	for _, statement := range []string{
		`INSERT INTO runs (started, ended)
			SELECT :to, ended FROM runs WHERE started < :from AND ended > :to`,
		`INSERT INTO stretches (target, started, repeat, ended, health, result)
			SELECT target, :to, repeat, ended, health, result FROM stretches WHERE started < :from AND ended > :to`,
		`UPDATE runs SET started = :to WHERE started >= :from AND started < :to AND ended > :to`,
		`UPDATE stretches SET started = :to WHERE started >= :from AND started < :to AND ended > :to`,
		`UPDATE runs SET ended = :from WHERE started < :from AND ended > :from`,
		`UPDATE stretches SET ended = :from WHERE started < :from AND ended > :from`,
		`DELETE FROM runs WHERE started >= :from AND started < :to`,
		`DELETE FROM stretches WHERE started >= :from AND started < :to`,
	} {
		if err := f.run(statement, sql.Named("from", replaced.from), sql.Named("to", replaced.to)); err != nil {
			return err
		}
	}
	if f.hasProbes() {
		return f.removeAllProbes(replaced)
	}
	return nil
}

func (f *historyFile) deleteBefore(keptFrom int64) error {
	if err := f.run("DELETE FROM stretches WHERE ended < ?", keptFrom); err != nil {
		return err
	}
	return f.run("DELETE FROM runs WHERE ended < ?", keptFrom)
}
