package db

import "testing"

func TestRegisterRejectsBad(t *testing.T) {
	for _, m := range []Migration{{}, {Version: 1, App: "a", Name: "Bad-Name", SQL: "x"}, {Version: 1, App: "a", Name: "ok"}} {
		func() {
			defer func() { recover() }()
			Register(m)
			t.Errorf("Register(%+v) لازم يرفض", m)
		}()
	}
}

func TestDuplicateVersionFails(t *testing.T) {
	saved := regs
	defer func() { regs = saved }()
	regs = nil
	Register(Migration{Version: 7, App: "a", Name: "one", SQL: "SELECT 1"})
	Register(Migration{Version: 7, App: "b", Name: "two", SQL: "SELECT 1"})
	if _, err := All(); err == nil {
		t.Fatal("رقم مكرر لازم يفشل")
	}
}
