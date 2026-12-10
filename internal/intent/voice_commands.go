package intent

import "strings"

// VoiceCommandGroup is one editable group shown in Settings > Speakers.
type VoiceCommandGroup struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Enabled bool `json:"enabled"`
	Words []string `json:"words"`
}

// DefaultVoiceCommands are the built-in phrases. They are editable like user-added phrases.
func DefaultVoiceCommands() []VoiceCommandGroup {
	return []VoiceCommandGroup{
		{ID:"pause", Title:"暂停播放", Enabled:true, Words:[]string{"暂停","暂停播放","暂停一下","先暂停"}},
		{ID:"resume", Title:"继续播放", Enabled:true, Words:[]string{"继续","继续播放","接着放","接着播"}},
		{ID:"next", Title:"下一首", Enabled:true, Words:[]string{"下一首","下一曲","切歌","换一首","换首歌","换一首歌","播放下一首"}},
		{ID:"previous", Title:"上一首", Enabled:true, Words:[]string{"上一首","上一曲","播放上一首"}},
		{ID:"stop", Title:"停止播放", Enabled:true, Words:[]string{"停止","停止播放","别放了","关闭音乐","停止音乐"}},
		{ID:"random", Title:"03 随机点歌", Enabled:true, Words:[]string{"随机播放","随机播放音乐","随机放歌","随机点歌","随便放","随便来","随便听点音乐","播放音乐","播放歌曲","放点音乐","放一点音乐","放一些音乐","来点音乐","来一点音乐","播点音乐","播放点音乐","播放一点音乐","随便放点音乐","随便放一点音乐","随机来点音乐","来点歌","放点歌","给我随机放歌","给我放点音乐","来点随机音乐"}},
		{ID:"favorite_add", Title:"收藏歌曲", Enabled:true, Words:[]string{"收藏","收藏这首歌","收藏一下","加入收藏","添加到收藏"}},
		{ID:"favorite_remove", Title:"取消收藏", Enabled:true, Words:[]string{"取消收藏","不收藏","移出收藏","从收藏里删掉"}},
	}
}

// ParseVoiceCommand first checks the editable phrase list. Legacy matching remains for
// song/artist/list/version requests, but editable actions only fire when their phrase exists.
func ParseVoiceCommand(query string, groups []VoiceCommandGroup) Intent {
	q := normalize(query)
	for _, g := range groups {
		if !g.Enabled { continue }
		for _, word := range g.Words {
			if normalize(word) != q || q == "" { continue }
			switch g.ID {
			case "pause","resume","next","previous","stop":
				return Intent{Kind:KindControl, Control:g.ID}
			case "random":
				return Intent{Kind:KindRandom}
			case "favorite_add":
				return Intent{Kind:KindFavorite, Control:"add", Follow:true}
			case "favorite_remove":
				return Intent{Kind:KindFavorite, Control:"remove", Follow:true}
			}
		}
	}
	in := Parse(query)
	// These actions are governed exclusively by the editable phrase list, so deleting or
	// disabling a built-in phrase really removes it from recognition.
	switch in.Kind {
	case KindControl, KindFavorite, KindRandom:
		return Intent{}
	default:
		return in
	}
}

// CleanVoiceCommands keeps only supported actions and normalises/deduplicates phrases.
func CleanVoiceCommands(groups []VoiceCommandGroup) []VoiceCommandGroup {
	defaults := DefaultVoiceCommands()
	byID := make(map[string]VoiceCommandGroup, len(groups))
	for _, g := range groups { byID[g.ID] = g }
	out := make([]VoiceCommandGroup, 0, len(defaults))
	seen := map[string]string{}
	for _, d := range defaults {
		g, ok := byID[d.ID]
		if !ok { g = d }
		g.ID, g.Title = d.ID, d.Title
		words := make([]string, 0, len(g.Words))
		local := map[string]bool{}
		for _, raw := range g.Words {
			w := strings.TrimSpace(raw)
			n := normalize(w)
			if n == "" || len([]rune(n)) > 30 || local[n] { continue }
			if owner, exists := seen[n]; exists && owner != g.ID { continue }
			local[n], seen[n] = true, g.ID
			words = append(words, w)
			if len(words) >= 50 { break }
		}
		g.Words = words
		out = append(out, g)
	}
	return out
}
