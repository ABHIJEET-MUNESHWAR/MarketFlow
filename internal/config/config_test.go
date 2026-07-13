package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	os.Clearenv()
	c := Load()
	if c.HTTPAddr != ":8082" {
		t.Fatalf("addr=%s", c.HTTPAddr)
	}
	if c.SettlementWorkers != 8 || c.AIProvider != "heuristic" {
		t.Fatalf("defaults: %+v", c)
	}
}

func TestLoadEnvOverride(t *testing.T) {
	os.Clearenv()
	t.Setenv("MARKETFLOW_HTTP_ADDR", ":9200")
	t.Setenv("MARKETFLOW_SETTLEMENT_WORKERS", "16")
	t.Setenv("MARKETFLOW_RAIL_TIMEOUT", "4s")
	c := Load()
	if c.HTTPAddr != ":9200" || c.SettlementWorkers != 16 || c.RailTimeout != 4*time.Second {
		t.Fatalf("override failed: %+v", c)
	}
}

func TestEmptyEnvTreatedAsUnset(t *testing.T) {
	os.Clearenv()
	t.Setenv("MARKETFLOW_HTTP_ADDR", "")
	if Load().HTTPAddr != ":8082" {
		t.Fatal("empty env should fall back to default")
	}
}
