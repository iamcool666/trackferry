package library

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"trackferry/internal/feiniu"
	"trackferry/internal/store"
)

// Remote is a library that lists its own songs (feiniu.Manager).
type Remote interface {
	Linked() bool
	Songs(ctx context.Context, page, size int) ([]feiniu.Song, int, error)
}

// RemotePrefix marks the Path of a song that 飞牛音乐 holds.
const RemotePrefix = "fn:"

const pageSize = 200

// sync mirrors 飞牛音乐's index. Nothing is removed unless every page was read.
func (l *Library) sync(ctx context.Context, id int64, rep *Report, known map[string]store.TrackRow) error {
	l.mu.Lock()
	rep.Source = "feiniu"
	l.mu.Unlock()
	roots := map[string]int{}
	got, total := 0, 0
	seen := make(map[string]bool, len(known))
	for page := 1; ; page++ {
		songs, n, err := l.Remote.Songs(ctx, page, pageSize)
		if err != nil {
			return err
		}
		var changed []store.TrackRow
		l.mu.Lock()
		total, rep.Total = n, n
		for _, s := range songs {
			got++
			l.seen++
			t, why := remoteRow(s)
			if why != "" {
				rep.Skipped++
				if rep.SkippedBy == nil {
					rep.SkippedBy, rep.SkippedSome = map[string]int{}, map[string][]string{}
				}
				rep.SkippedBy[why]++
				if len(rep.SkippedSome[why]) < 3 {
					rep.SkippedSome[why] = append(rep.SkippedSome[why], skippedName(s))
				}
				continue
			}
			i, ok := roots[t.Root]
			if !ok {
				i = len(rep.Roots)
				roots[t.Root] = i
				rep.Roots = append(rep.Roots, RootReport{Name: t.Root, Samples: []string{}})
			}
			rep.Roots[i].Tracks++
			old := known[t.Path]
			t.ID = old.ID
			if t.Cover == "" && strings.HasPrefix(old.Cover, NetCover) {
				t.Cover = old.Cover // found online; 飞牛 has none
			}
			seen[t.Path] = true
			if old.ID == 0 || old != t {
				changed = append(changed, t)
				rep.Added++
			}
		}
		l.mu.Unlock()
		if len(changed) > 0 {
			if err := l.st.SaveTracks(ctx, id, changed, nil); err != nil {
				return err
			}
		}
		if len(songs) < pageSize || got >= total {
			break
		}
	}
	if got < total {
		return fmt.Errorf("飞牛音乐说有 %d 首，只读到 %d 首", total, got)
	}
	l.mu.Lock()
	for why, n := range rep.SkippedBy {
		l.log.Info("曲库　飞牛里这些歌没收进来", "原因", skipReasons[why], "首数", n, "例如", strings.Join(rep.SkippedSome[why], "；"))
	}
	l.mu.Unlock()
	var n int64
	var gone []int64
	for p, t := range known {
		if !seen[p] {
			gone = append(gone, t.ID)
		}
	}
	for part := range slices.Chunk(gone, 500) {
		if err := l.st.DropTracks(ctx, part); err != nil {
			return err
		}
		n += int64(len(part))
	}
	l.mu.Lock()
	rep.Removed = n
	same := rep.Added == 0 && n == 0
	l.mu.Unlock()
	if same {
		return nil // the index in memory is this one
	}
	return l.Load(ctx)
}

// skipReasons says why a song of 飞牛音乐 was left out, for the log; the page has its own words.
var skipReasons = map[string]string{"cue": "CUE 分轨", "format": "格式不支持", "dts": "DTS 编码", "broken": "飞牛没给出歌的信息"}

// skippedName is how a left-out song is shown: its file, else its title, with what 飞牛 says it is.
func skippedName(s feiniu.Song) string {
	name := path.Base(s.Audio.Path)
	if s.Audio.Path == "" {
		name = s.Title
	}
	if f := strings.TrimSpace(s.Audio.Format + " " + s.Audio.Codec); f != "" {
		name += "（" + f + "）"
	}
	return name
}

// remoteRow converts a song; why says what kept it out ("" when it is in): see skipReasons.
// A song without a title is named after its file, as the music folder does.
func remoteRow(s feiniu.Song) (store.TrackRow, string) {
	format := formats[strings.ToLower(path.Ext(s.Audio.Path))]
	if format == "" {
		format = formats["."+strings.ToLower(s.Audio.Format)]
	}
	if format == "" {
		format = formats["."+strings.ToLower(s.Audio.Container)]
	}
	title := strings.TrimSpace(s.Title)
	if title == "" && s.Audio.Path != "" {
		title = strings.TrimSpace(strings.TrimSuffix(path.Base(s.Audio.Path), path.Ext(s.Audio.Path)))
	}
	switch {
	case s.GUID == "" || title == "":
		return store.TrackRow{}, "broken"
	case s.Cue:
		return store.TrackRow{}, "cue"
	case format == "":
		return store.TrackRow{}, "format"
	case strings.Contains(strings.ToLower(s.Audio.Codec), "dts"):
		return store.TrackRow{}, "dts"
	}
	var as []string
	for _, a := range s.Artists {
		if a.Name != "" {
			as = append(as, a.Name)
		}
	}
	t := store.TrackRow{Path: RemotePrefix + s.GUID, GUID: s.GUID, Root: libraryOf(s.Audio.Path), Size: s.Audio.Size, Title: title,
		Artist: strings.Join(as, "/"), Cover: s.CoverID, DurationMS: int64(s.Duration), Format: format,
		SampleRate: s.Audio.SampleRate, Bits: s.Audio.Bits, Tagged: strings.TrimSpace(s.Title) != "", Favorite: s.Favorite, AddedMS: s.Created * 1000}
	if strings.EqualFold(s.Audio.Codec, "alac") {
		t.Format = "alac"
	}
	if s.Album != nil {
		t.Album, t.AlbumID = s.Album.Name, s.Album.GUID
		if t.Cover == "" {
			t.Cover = s.Album.CoverID
		}
	}
	return t, ""
}

// libraryOf names the shared folder a song lies in: "/vol1/1000/音乐/…" is 音乐.
func libraryOf(p string) string {
	f := strings.Split(strings.Trim(p, "/"), "/")
	if len(f) > 3 && strings.HasPrefix(f[0], "vol") {
		return f[2]
	}
	return "飞牛音乐"
}
