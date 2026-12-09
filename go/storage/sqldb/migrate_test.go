package sqldb_test

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"hop.top/kit/go/storage/sqldb"
)

// TestMigrateSparseVersions: a map with a gap applies every version, in
// ascending order, not just those below len(map).
func TestMigrateSparseVersions(t *testing.T) {
	db, err := sqldb.Open(sqldb.Options{Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	err = sqldb.Migrate(db, "schema_versions", map[int]string{
		1: "CREATE TABLE ran (v INTEGER)",
		2: "INSERT INTO ran VALUES (2)",
		5: "INSERT INTO ran VALUES (5)",
		9: "INSERT INTO ran VALUES (9)",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := queryInts(t, db, "SELECT v FROM ran ORDER BY rowid"), []int{2, 5, 9}; !slices.Equal(got, want) {
		t.Errorf("ran = %v, want %v (applied in ascending order)", got, want)
	}
	if got, want := queryInts(t, db, "SELECT version FROM schema_versions ORDER BY version"), []int{1, 2, 5, 9}; !slices.Equal(got, want) {
		t.Errorf("recorded = %v, want %v", got, want)
	}
}

// TestMigrateAppliesLaterVersions: a version added after the first run is
// applied by the next one, gap or not.
func TestMigrateAppliesLaterVersions(t *testing.T) {
	db, err := sqldb.Open(sqldb.Options{Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	m := map[int]string{1: "CREATE TABLE ran (v INTEGER)"}
	if err := sqldb.Migrate(db, "schema_versions", m); err != nil {
		t.Fatal(err)
	}
	m[4] = "INSERT INTO ran VALUES (4)"
	if err := sqldb.Migrate(db, "schema_versions", m); err != nil {
		t.Fatal(err)
	}
	if got, want := queryInts(t, db, "SELECT v FROM ran"), []int{4}; !slices.Equal(got, want) {
		t.Errorf("ran = %v, want %v", got, want)
	}
}

// TestMigrateFailureRollsBackVersion: a failing version leaves no record
// and no partial effect; earlier versions stay applied.
func TestMigrateFailureRollsBackVersion(t *testing.T) {
	db, err := sqldb.Open(sqldb.Options{Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	err = sqldb.Migrate(db, "schema_versions", map[int]string{
		1: "CREATE TABLE ran (v INTEGER)",
		2: "INSERT INTO ran VALUES (2); INSERT INTO missing VALUES (1)",
	})
	if err == nil {
		t.Fatal("Migrate succeeded with a failing version")
	}
	if got, want := queryInts(t, db, "SELECT version FROM schema_versions"), []int{1}; !slices.Equal(got, want) {
		t.Errorf("recorded = %v, want %v", got, want)
	}
	if got := queryInts(t, db, "SELECT v FROM ran"); len(got) != 0 {
		t.Errorf("failed version left rows: %v", got)
	}
}

func queryInts(t *testing.T, db *sql.DB, q string) []int {
	t.Helper()
	rows, err := db.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

const (
	migrateHelperEnv  = "SQLDB_MIGRATE_HELPER"
	migrateBarrierEnv = "SQLDB_MIGRATE_BARRIER"
	migrateIDEnv      = "SQLDB_MIGRATE_ID"
	migrateProcs      = 12
	migrateRounds     = 6
)

var raceMigrations = map[int]string{
	1: "CREATE TABLE ran (v INTEGER)",
	2: "CREATE TABLE a (id INTEGER); INSERT INTO ran VALUES (2)",
	3: "CREATE TABLE b (id INTEGER); INSERT INTO ran VALUES (3)",
	7: "CREATE TABLE c (id INTEGER); INSERT INTO ran VALUES (7)",
}

// TestMigrateHelperProcess is the child half of
// TestMigrateAcrossProcesses; it is a no-op in a normal run.
func TestMigrateHelperProcess(t *testing.T) {
	path := os.Getenv(migrateHelperEnv)
	if path == "" {
		t.Skip("helper process only")
	}
	barrier := os.Getenv(migrateBarrierEnv)
	_ = os.WriteFile(filepath.Join(barrier, "ready-"+os.Getenv(migrateIDEnv)), nil, 0o600)
	db, err := sqldb.Open(sqldb.Options{Path: path, BusyTimeout: 1})
	if err != nil {
		fmt.Fprintf(os.Stderr, "open: %v\n", err)
		os.Exit(3)
	}
	defer db.Close()
	if err := sqldb.Migrate(db, "schema_versions", raceMigrations); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(5)
	}
}

// TestMigrateAcrossProcesses: processes migrating one file at the same
// moment all succeed and each version runs exactly once. The parent holds
// the write lock while the children start, then releases it so they all
// contend at once.
func TestMigrateAcrossProcesses(t *testing.T) {
	for round := range migrateRounds {
		dir := t.TempDir()
		barrier := filepath.Join(dir, "barrier")
		if err := os.Mkdir(barrier, 0o750); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "db.sqlite")
		db, err := sqldb.Open(sqldb.Options{Path: path})
		if err != nil {
			t.Fatal(err)
		}
		ctx := context.Background()
		holder, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := holder.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
			t.Fatal(err)
		}

		cmds := make([]*exec.Cmd, migrateProcs)
		outs := make([]*bytes.Buffer, migrateProcs)
		for i := range cmds {
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMigrateHelperProcess$")
			cmd.Env = append(os.Environ(),
				migrateHelperEnv+"="+path,
				migrateBarrierEnv+"="+barrier,
				fmt.Sprintf("%s=%d", migrateIDEnv, i))
			outs[i] = new(bytes.Buffer)
			cmd.Stdout, cmd.Stderr = outs[i], outs[i]
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			cmds[i] = cmd
		}
		deadline := time.Now().Add(60 * time.Second)
		for {
			ready, _ := filepath.Glob(filepath.Join(barrier, "ready-*"))
			if len(ready) == migrateProcs {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("round %d: %d of %d children started", round, len(ready), migrateProcs)
			}
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(200 * time.Millisecond) // children now block on the lock
		if _, err := holder.ExecContext(ctx, "COMMIT"); err != nil {
			t.Fatal(err)
		}
		_ = holder.Close()

		var failed []string
		for i, cmd := range cmds {
			if err := cmd.Wait(); err != nil {
				failed = append(failed, fmt.Sprintf("%v: %s", err, bytes.TrimSpace(outs[i].Bytes())))
			}
		}
		if len(failed) > 0 {
			t.Fatalf("round %d: %d of %d migrators failed; first: %s", round, len(failed), migrateProcs, failed[0])
		}
		if got, want := queryInts(t, db, "SELECT version FROM schema_versions ORDER BY version"), []int{1, 2, 3, 7}; !slices.Equal(got, want) {
			t.Errorf("round %d: recorded = %v, want %v", round, got, want)
		}
		if got, want := queryInts(t, db, "SELECT v FROM ran ORDER BY v"), []int{2, 3, 7}; !slices.Equal(got, want) {
			t.Errorf("round %d: ran = %v, want each version once: %v", round, got, want)
		}
		_ = db.Close()
	}
}
