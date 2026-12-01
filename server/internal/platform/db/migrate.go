// Package db — الاتصال بالقاعدة والترحيلات.
// كل تطبيق يسجل ترحيلاته بـRegister من init(). الرقم عالمي وما يتكرر،
// والترحيل الي انطبق ما يتعدل أبداً (نحفظ بصمته ونرفض لو تغيّر).
package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"sync"
)

type Migration struct {
	Version int    // رقم عالمي: 1، 2، 3…
	App     string // التطبيق صاحبه
	Name    string // snake_case قصير
	SQL     string
}

var (
	mu   sync.Mutex
	regs []Migration
)

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func Register(m Migration) {
	if m.Version <= 0 || m.App == "" || !nameRe.MatchString(m.Name) || m.SQL == "" {
		panic(fmt.Sprintf("db: ترحيل ناقص أو غلط %d_%s", m.Version, m.Name))
	}
	mu.Lock()
	defer mu.Unlock()
	regs = append(regs, m)
}

// All الترحيلات مرتبة، ويا فحص التكرار.
func All() ([]Migration, error) {
	mu.Lock()
	defer mu.Unlock()
	out := append([]Migration(nil), regs...)
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	for i := 1; i < len(out); i++ {
		if out[i].Version == out[i-1].Version {
			return nil, fmt.Errorf("db: الرقم %d مكرر (%s و %s)", out[i].Version, out[i-1].Name, out[i].Name)
		}
	}
	return out, nil
}

func checksum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// Migrate يطبق الناقص، كل ترحيل بمعاملة وحدة. ترحيل قديم تغيّر نصه = خطأ.
func Migrate(conn *sql.DB) error {
	list, err := All()
	if err != nil {
		return err
	}
	if _, err := conn.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version integer PRIMARY KEY,
		app text NOT NULL,
		name text NOT NULL,
		checksum text NOT NULL,
		applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	for _, m := range list {
		var sum string
		err := conn.QueryRow(`SELECT checksum FROM schema_migrations WHERE version = $1`, m.Version).Scan(&sum)
		if err == nil {
			if sum != checksum(m.SQL) {
				return fmt.Errorf("db: الترحيل %d_%s انطبق وتغيّر نصه — اكتب ترحيل جديد بدل التعديل", m.Version, m.Name)
			}
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		tx, err := conn.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(m.SQL); err != nil {
			tx.Rollback()
			return fmt.Errorf("db: %d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, app, name, checksum) VALUES ($1,$2,$3,$4)`,
			m.Version, m.App, m.Name, checksum(m.SQL)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
