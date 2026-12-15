package database

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

func TestExpectedSchemaVersionMatchesMigrations(t *testing.T) {
	entries, err := os.ReadDir("../../migrations")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`^(\d+)_.*\.up\.sql$`)
	highest := 0
	for _, entry := range entries {
		if m := pattern.FindStringSubmatch(entry.Name()); m != nil {
			if n, _ := strconv.Atoi(m[1]); n > highest {
				highest = n
			}
		}
	}
	if highest != ExpectedSchemaVersion {
		t.Fatalf("ExpectedSchemaVersion = %d, newest migration = %d", ExpectedSchemaVersion, highest)
	}
}
