package intent

import "testing"

func TestParseVoiceCommandUsesEditablePhrases(t *testing.T) {
	groups := DefaultVoiceCommands()
	got := ParseVoiceCommand("暂停一下", groups)
	if got.Kind != KindControl || got.Control != "pause" { t.Fatalf("got %#v", got) }

	groups[0].Words = []string{"先歇会儿"}
	if got := ParseVoiceCommand("暂停一下", groups); got.Music() { t.Fatalf("deleted default phrase still matched: %#v", got) }
	if got := ParseVoiceCommand("先歇会儿", groups); got.Kind != KindControl || got.Control != "pause" { t.Fatalf("custom phrase did not match: %#v", got) }
}

func TestParseVoiceCommandCanDisableGroup(t *testing.T) {
	groups := DefaultVoiceCommands()
	groups[0].Enabled = false
	if got := ParseVoiceCommand("暂停", groups); got.Music() { t.Fatalf("disabled group matched: %#v", got) }
}

func TestParseVoiceCommandKeepsSongRequests(t *testing.T) {
	groups := DefaultVoiceCommands()
	if got := ParseVoiceCommand("播放周杰伦的晴天", groups); got.Kind != KindSong || got.Title != "晴天" { t.Fatalf("song request changed: %#v", got) }
}

func TestCleanVoiceCommandsKeepsOnlyKnownActionsAndDeduplicates(t *testing.T) {
	got := CleanVoiceCommands([]VoiceCommandGroup{
		{ID:"pause", Enabled:true, Words:[]string{"暂停","停一下","停一下"}},
		{ID:"not-supported", Enabled:true, Words:[]string{"随便"}},
		{ID:"resume", Enabled:false, Words:[]string{"暂停"}},
	})
	if len(got) != 8 { t.Fatalf("got %d groups", len(got)) }
	if len(got[0].Words) != 2 { t.Fatalf("pause words: %#v", got[0].Words) }
	if len(got[1].Words) != 0 || got[1].Enabled { t.Fatalf("resume duplicate phrase should be removed: %#v", got[1]) }
}
