package store

import (
	"path/filepath"
	"testing"

	"invoiceaudit/internal/domain"
)

func TestPersistAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "data.json")
	st, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Snapshot().Suppliers) != 3 {
		t.Fatal("seed suppliers should be created on first run")
	}

	err = st.Mutate(func(d *domain.StoreData) error {
		d.Invoices = append(d.Invoices, domain.Invoice{ID: "INV-TEST", Merchant: "测试商户", Status: domain.StatusPending})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	reloaded, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Snapshot()
	if len(got.Invoices) != 1 || got.Invoices[0].ID != "INV-TEST" {
		t.Fatalf("mutation was not persisted: %+v", got.Invoices)
	}
}

func TestMutateRollbackOnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	st, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	before := st.Snapshot()
	err = st.Mutate(func(d *domain.StoreData) error {
		d.Invoices = append(d.Invoices, domain.Invoice{ID: "SHOULD-ROLLBACK"})
		return ErrNotFound
	})
	if err == nil {
		t.Fatal("expected error")
	}
	after := st.Snapshot()
	if len(after.Invoices) != len(before.Invoices) {
		t.Fatal("failed mutation must not persist partial changes")
	}
}
