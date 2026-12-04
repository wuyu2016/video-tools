package loudness

import "testing"

func TestParseVolumeDetect(t *testing.T) {
	out := `[Parsed_volumedetect_0 @ 000001] mean_volume: -23.5 dB
[Parsed_volumedetect_0 @ 000001] max_volume: -1.2 dB`
	rep, err := parse(out)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if rep.MeanDB != -23.5 || rep.MaxDB != -1.2 {
		t.Errorf("unexpected report: %+v", rep)
	}
}

func TestParseMissingVolume(t *testing.T) {
	if _, err := parse("no volume summary here"); err == nil {
		t.Error("expected error when summary is missing")
	}
}
