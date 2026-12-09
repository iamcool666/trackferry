package xiaomi

import "testing"

func TestNoFLACModels(t *testing.T) {
	if !NoFLAC("L05B") {
		t.Fatal("known FLAC-incompatible model was not recognised")
	}
	if NoFLAC("LX06") {
		t.Fatal("LX06 is known to play FLAC")
	}
}
