package api

import (
	"io/fs"
	"net/http"
	"os"

	"trackferry/internal/cache"
	"trackferry/internal/space"
)

// Space is one thing kept in the data folder that the storage page reports.
type Space struct {
	Kind  string      // mp3 | covers | thumbs | db
	Path  string      // a folder, or for db the database file
	Files space.Files // what of the folder is kept; not for db
}

type spaceView struct {
	Kind      string `json:"kind"`
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	Files     int    `json:"files"`
	Clearable bool   `json:"clearable"`
}

type storageView struct {
	Data struct {
		Dir   string `json:"dir"`
		Free  int64  `json:"free_bytes,omitempty"`
		Total int64  `json:"disk_bytes,omitempty"`
	} `json:"data"`
	Songs   *cache.Status `json:"songs"`      // null: online songs cannot be kept
	Parts   []spaceView   `json:"parts"`      // besides the songs
	LimitMB int           `json:"limit_mb"`   // one for every cache, songs included; -1: none
	Used    int64         `json:"used_bytes"` // what counts toward it
	// Transcode is where the converted copies go (#55): "data", or "cache" on the disk mounted
	// for the cache. CanCache: that disk is there to choose.
	Transcode struct {
		Place    string `json:"place"`
		CanCache bool   `json:"can_cache"`
	} `json:"transcode"`
}

// SettingTranscode keeps where the converted copies go: "cache" for the disk mounted for the
// cache, else the data folder.
const SettingTranscode = "transcode.place"

// TranscodePlace is the folder the converted copies go to for a setting, and the place it
// stands for: the cache disk only when it is there (cacheDir is not "").
func TranscodePlace(setting, dataDir, cacheDir string) (dir, place string) {
	if setting == "cache" && cacheDir != "" {
		return cacheDir, "cache"
	}
	return dataDir, "data"
}

func (s *Server) transcodePlace() string {
	if s.Stream != nil && s.Stream.MP3 != nil && s.TranscodeCache != "" && s.Stream.MP3.Where() == s.TranscodeCache {
		return "cache"
	}
	return "data"
}

// storageTranscode moves where the converted copies go; what was converted before is removed.
func (s *Server) storageTranscode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Place string `json:"place"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Place != "data" && req.Place != "cache" || s.Stream == nil || s.Stream.MP3 == nil {
		writeError(w, http.StatusBadRequest, "bad_place", "只能放在数据目录或缓存盘")
		return
	}
	if req.Place == "cache" && s.TranscodeCache == "" {
		writeError(w, http.StatusBadRequest, "no_cache_disk", "没有挂载缓存盘：给容器挂一个目录到 /cache，重启后再选")
		return
	}
	if err := s.Store.SetSetting(r.Context(), SettingTranscode, req.Place); err != nil {
		writeError(w, http.StatusInternalServerError, "internal", err.Error())
		return
	}
	dir, _ := TranscodePlace(req.Place, s.TranscodeData, s.TranscodeCache)
	s.Stream.MP3.SetDir(dir)
	s.Log.Info("缓存　转码的文件换了地方，原来转好的已删", "目录", dir)
	s.storage(w, r)
}

func (s *Server) storage(w http.ResponseWriter, _ *http.Request) {
	var v storageView
	v.Data.Dir = s.Config.DataDir
	v.Data.Free, v.Data.Total, _ = cache.Space(s.Config.DataDir)
	if s.Cache != nil {
		st := s.Cache.Status()
		v.Songs = &st
	}
	v.LimitMB = space.DefaultMB
	if s.Space != nil {
		v.LimitMB = s.Space.LimitMB()
	}
	if v.Songs != nil {
		v.Used = v.Songs.Bytes
	}
	v.Transcode.Place, v.Transcode.CanCache = s.transcodePlace(), s.TranscodeCache != ""
	v.Parts = []spaceView{}
	for _, p := range s.Spaces {
		pv := spaceView{Kind: p.Kind, Path: p.Path, Clearable: p.Kind != "db"}
		if p.Kind != "db" {
			pv.Path = p.Files.Real()
		}
		if p.Kind == "db" {
			for _, end := range []string{"", "-wal", "-shm"} {
				if fi, err := os.Stat(p.Path + end); err == nil {
					pv.Bytes += fi.Size()
				}
			}
		} else {
			p.Files.Walk(func(_ string, fi fs.FileInfo) { pv.Bytes += fi.Size(); pv.Files++ })
			v.Used += pv.Bytes
		}
		v.Parts = append(v.Parts, pv)
	}
	writeJSON(w, http.StatusOK, v)
}

// storageClear empties one kind; each is made again when it is next needed.
func (s *Server) storageClear(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if kind == "songs" {
		if s.Cache != nil {
			s.Cache.Clear()
		}
		s.storage(w, r)
		return
	}
	for _, p := range s.Spaces {
		if p.Kind == kind && kind != "db" {
			p.Files.Walk(func(f string, _ fs.FileInfo) { os.Remove(f) })
			s.storage(w, r)
			return
		}
	}
	writeError(w, http.StatusNotFound, "not_found", "没有这一类")
}
