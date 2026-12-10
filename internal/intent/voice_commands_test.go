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


func TestRandomMusicPhraseVariants(t *testing.T) {
	groups := DefaultVoiceCommands()
	for _, phrase := range []string{"放点音乐", "放一点音乐", "放一些音乐", "来点音乐", "来一点音乐", "播点音乐", "播放点音乐", "播放一点音乐", "随便放点音乐", "随便放一点音乐", "随机来点音乐", "来点歌", "放点歌"} {
		got := ParseVoiceCommand(phrase, groups)
		if got.Kind != KindRandom {
			t.Errorf("%q: got %#v, want random", phrase, got)
		}
	}
}

func TestRandomCustomPhrasesOnlyTriggerRandom(t *testing.T) {
	groups := DefaultVoiceCommands()
	var random VoiceCommandGroup
	for _, group := range groups {
		if group.ID == "random" {
			random = group
			break
		}
	}
	if random.Title != "03 随机点歌" {
		t.Fatalf("random group title = %q", random.Title)
	}
	for _, phrase := range []string{
		"随机播放音乐", "随机放歌", "随机点歌", "随便听点音乐",
		"放点音乐", "给我随机放歌", "给我放点音乐", "来点随机音乐",
	} {
		got := ParseVoiceCommand(phrase, groups)
		if got.Kind != KindRandom {
			t.Errorf("%q: got %#v, want random", phrase, got)
		}
	}
	for i := range groups {
		if groups[i].ID == "random" {
			groups[i].Enabled = false
		}
	}
	if got := ParseVoiceCommand("放点音乐", groups); got.Music() {
		t.Fatalf("disabled random group still matched: %#v", got)
	}
}
