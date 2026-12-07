package winsys

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func TestEveryMappedZoneLoads(t *testing.T) {
	for k, v := range windowsZones {
		if _, err := time.LoadLocation(v); err != nil {
			t.Errorf("%s -> %s: %v", k, v, err)
		}
	}
	if IANAZone("India Standard Time") != "Asia/Calcutta" || IANAZone("nope") != "" {
		t.Fatal("lookup")
	}
}
