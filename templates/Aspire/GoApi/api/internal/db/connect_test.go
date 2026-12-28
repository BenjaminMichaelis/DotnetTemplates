package db_test

import (
	"testing"

	"example.com/goapi/internal/db"
)

func TestHasNoTransaction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		migration string
		want      bool
	}{
		{"annotation", "-- +goose NO TRANSACTION\n-- +goose Up\nSELECT 1;\n", true},
		{"lowercase, as goose accepts", "-- +goose no transaction\n-- +goose Up\n", true},
		{"no space after --", "--+goose No Transaction\r\n-- +goose Up\r\n", true},
		{"after Up", "-- +goose Up\n-- +goose NO TRANSACTION\nSELECT 1;\n", true},
		{"transactional", "-- +goose Up\nCREATE TABLE t (id INT);\n-- +goose Down\nDROP TABLE t;\n", false},
		{"mentioned in a plain comment", "-- runs with NO TRANSACTION elsewhere\n-- +goose Up\n", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := db.HasNoTransaction(test.migration); got != test.want {
				t.Fatalf("HasNoTransaction(%q) = %v, want %v", test.migration, got, test.want)
			}
		})
	}
}
