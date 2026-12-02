// Command trackferry runs the TrackFerry home song-request service.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the runtime image has no zoneinfo
	"trackferry/internal/cast"
	"trackferry/internal/comments"
	"trackferry/internal/fill"
	"trackferry/internal/netcover"
	"trackferry/internal/tv"
	"unicode/utf8"

	"trackferry/internal/aimode"
	"trackferry/internal/api"
	"trackferry/internal/auth"
	"trackferry/internal/cache"
	"trackferry/internal/config"
	"trackferry/internal/feiniu"
	"trackferry/internal/fscheck"
	"trackferry/internal/home"
	"trackferry/internal/intent"
	"trackferry/internal/library"
	"trackferry/internal/live"
	"trackferry/internal/logx"
	"trackferry/internal/observe"
	"trackferry/internal/online"
	"trackferry/internal/privs"
	"trackferry/internal/relay"
	"trackferry/internal/routing"
	"trackferry/internal/store"
	"trackferry/internal/stream"
	"trackferry/internal/takeover"
	"trackferry/internal/update"
	"trackferry/internal/webui"
	"trackferry/internal/xiaomi"
)

// Set at build time with -ldflags "-X main.version=... -X main.commit=...".
var (
	version = "dev"
	commit  = "unknown"
	// This fork's own releases, not upstream's: its versions are behind ours from 1.6.1 on, so
	// asking it would always answer that there is nothing new.
	repo = "workroom2008/trackferry" // where releases are published
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	// Before anything in the data folder is read, let alone run.
	if err := drop(cmd); err != nil {
		fmt.Fprintln(os.Stderr, "trackferry:", err)
		os.Exit(1)
	}
	var err error
	switch cmd {
	case "serve", "setup-code", "reset-admin":
		launch(cmd == "serve")
	}
	switch cmd {
	case "serve":
		err = serve()
	case "relay":
		err = runRelay()
	case "healthcheck":
		err = healthcheck()
	case "setup-code":
		err = setupCode()
	case "reset-admin":
		err = resetAdmin()
	case "version":
		fmt.Printf("trackferry %s (%s)\n", version, commit)
	default:
		err = fmt.Errorf("unknown command %q (want serve, relay, healthcheck, setup-code, reset-admin or version)", cmd)
	}
	if errors.Is(err, errRestart) {
		err = update.Relaunch(handOver)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "trackferry:", err)
		os.Exit(1)
	}
}

// dataMount is where the image keeps its data; only this and the relay's volume are ever
// given away, whatever a configuration file says.
const dataMount = "/data"

// cacheMount is where the kept online songs go when a folder was mounted for them. The image
// has no /cache, so the folder above exists only then.
const cacheMount = "/cache/trackferry"

func isDir(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

// openCache uses the mounted folder if it can be written, else the data folder.
func openCache(data string, limitMB int, log *slog.Logger) (*cache.Cache, error) {
	dir := filepath.Join(data, "cache")
	if isDir(filepath.Dir(cacheMount)) {
		c, err := cache.Open(dir, cacheMount, limitMB, log)
		if err == nil {
			return c, nil
		}
		log.Warn("缓存　挂载的目录不能写，这次放在 data/cache", "目录", filepath.Dir(cacheMount), "原因", err,
			"解决", fmt.Sprintf("给身份 %d:%d 写权限，然后重启容器", os.Getuid(), os.Getgid()))
	}
	return cache.Open(dir, "", limitMB, log)
}

// drop leaves root behind, after handing over the folders the command is the owner of.
func drop(cmd string) error {
	var dirs []string
	switch cmd {
	case "serve":
		dirs = []string{dataMount, filepath.Dir(relay.Socket)}
		if os.Geteuid() == 0 && isDir(filepath.Dir(cacheMount)) { // never the mount itself: it may hold other things
			os.Mkdir(cacheMount, 0o700)
			dirs = append(dirs, cacheMount)
		}
	case "relay":
		dirs = []string{filepath.Dir(relay.Socket)}
	}
	err := privs.Drop(dirs...)
	if errors.Is(err, privs.ErrCannotDrop) && cmd != "healthcheck" {
		logx.Banner(os.Stderr, "启动不了：不能切换到普通身份",
			logx.Row{Name: "原因", Value: err.Error()},
			logx.Row{Name: "解决", Value: "compose.yaml 里加 cap_add: [CHOWN, DAC_OVERRIDE, SETGID, SETUID]"},
			logx.Row{Name: "或者", Value: "用 user 指定身份，并把 data 的属主改成它"})
	}
	return err
}

// errRestart asks main to start again, into an update.
var errRestart = errors.New("restart")

// handOver replaces this process, keeping its process ID and arguments.
func handOver(path string, env []string) error {
	args := append([]string{path}, os.Args[1:]...)
	return syscall.Exec(path, args, env)
}

// launch runs the version installed from the settings page, if there is one.
func launch(serving bool) {
	cfg, err := config.Load(configPath())
	if err != nil {
		return // the command reports it
	}
	if note := update.Launch(cfg.DataDir, version, serving, handOver); note != "" {
		newLog().Warn("更新　" + note)
	}
}

func configPath() string {
	if p := os.Getenv("TRACKFERRY_CONFIG"); p != "" {
		return p
	}
	return "/data/config.yaml"
}

func newLog() *slog.Logger {
	return logx.New(os.Stdout, os.Getenv("TRACKFERRY_LOG"), os.Getenv("TRACKFERRY_DEBUG") != "")
}

// writable explains a data folder that the identity we run as cannot write, and that could
// not be given to it: the container was told who to be, or the mount refuses.
func writable(dir string) error {
	d := fscheck.CheckData(dir)
	if d.Writable {
		return nil
	}
	logx.Banner(os.Stderr, "启动不了：数据目录不可写",
		logx.Row{Name: "目录", Value: dir + "（compose.yaml 同级的 data）"},
		logx.Row{Name: "原因", Value: d.Error},
		logx.Row{Name: "解决", Value: fmt.Sprintf("在 compose.yaml 所在目录执行 sudo chown -R %d:%d data", os.Getuid(), os.Getgid())},
		logx.Row{Name: "然后", Value: "docker compose restart"},
		logx.Row{Name: "或者", Value: "换成最新的 compose.yaml（没有 user 一行），启动时会自动处理"})
	return errors.New("data directory is not writable: " + d.Error)
}

func serve() error {
	log := newLog()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(configPath())
	if err != nil {
		return err
	}
	if err := writable(cfg.DataDir); err != nil {
		return err
	}
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "trackferry.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	boot, err := st.RecordBoot(ctx, version, commit, time.Now())
	if err != nil {
		return err
	}
	token, err := api.LoadOrCreateToken(filepath.Join(cfg.DataDir, "private", "admin_token"))
	if err != nil {
		return err
	}

	private := filepath.Join(cfg.DataDir, "private")
	setupCodePath := filepath.Join(private, "setup_code")
	firstCode := ""
	// Deliberately logged: whoever can read the container log owns the install.
	showCode := func(code string) { logx.SetupCode(os.Stdout, code, cfg.PublicBaseURL) }
	if _, err := st.AdminCredential(ctx); errors.Is(err, store.ErrNotFound) {
		if firstCode, err = auth.LoadOrCreateSetupCode(setupCodePath); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	sink := func(ctx context.Context, found []xiaomi.Device) error {
		devs := make([]store.DiscoveredDevice, 0, len(found))
		for _, d := range found {
			devs = append(devs, store.DiscoveredDevice{DeviceID: d.DeviceID, Name: d.Name, Alias: d.Alias,
				Model: d.Model, Hardware: d.Hardware, MiotDID: d.MiotDID, Presence: d.Presence})
		}
		res, err := st.SyncDevices(ctx, devs, time.Now())
		if err == nil {
			log.Info("音箱　列表已保存", "新增", res.Added, "更新", res.Updated, "不见了", res.Missing)
		}
		return err
	}
	xm, err := xiaomi.NewManager(xiaomi.NewClient(xiaomi.DefaultEndpoints), filepath.Join(private, "xiaomi.json"), sink, log)
	if err != nil {
		return err
	}
	go xm.Run(ctx)
	hub := live.New()
	// 页面里改过的地址存在设置里，优先于配置文件；这样装完能自己修，不用改文件重启。
	// 部署时写的那个另外记着：页面上「恢复成部署配置」要回到它，而不是回到刚存的值。
	deployURL := cfg.PublicBaseURL
	if v, err := st.Setting(ctx, api.SettingPublicURL); err == nil && strings.TrimSpace(v) != "" {
		cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(v), "/")
	}
	streams := stream.New(cfg.PublicBaseURL, cfg.MusicDir)
	streams.Log = log
	mb := cfg.MP3CacheMB
	if mb <= 0 {
		mb = 2048
	}
	// Without ffmpeg it still keeps what 飞牛音乐 converts.
	ff := stream.FindFFmpeg(cfg.FFmpeg)
	streams.MP3 = stream.NewMP3(ff, filepath.Join(cfg.DataDir, "mp3"), int64(mb)<<20)
	if ff != "" {
		log.Info("转码　找到 ffmpeg，音箱可以打开“无损转 MP3”", "路径", ff, "缓存上限MB", mb)
	} else if cfg.FFmpeg != "" {
		log.Warn("转码　配置的 ffmpeg 找不到，“无损转 MP3”不可用", "配置", cfg.FFmpeg)
	}
	if streams.Ready() != nil {
		log.Warn("配置　没有填 TRACKFERRY_URL，音箱取不到歌，接管不会开始")
	}
	if err := st.FailRunningRuns(ctx, time.Now()); err != nil {
		return err
	}
	engine := takeover.New(xm, st, log, takeover.DefaultTiming)
	engine.Style = func(id string) string {
		d, err := st.Device(ctx, id)
		if err != nil {
			return takeover.HushNormal
		}
		return takeover.HushStyle(d.Hush, d.Hardware, d.MiotDID)
	}
	engine.Floor = func(id string) int {
		if d, err := st.Device(ctx, id); err == nil {
			if n, ok := xiaomi.VolumeFloor(d.Hardware); ok {
				return n
			}
		}
		return takeover.DefaultFloor
	}
	engine.Deep = func(c context.Context, id string, on bool) error {
		d, err := st.Device(ctx, id)
		if err != nil || !xiaomi.CanHush(d.Hardware, d.MiotDID) {
			return nil
		}
		return xm.Hush(c, d.Hardware, d.MiotDID, on)
	}
	go func() { // what the first request would otherwise wait for
		defer logx.Recover(log, "音箱")
		devs, _ := st.Devices(ctx)
		for _, d := range devs {
			if !d.InAccount || d.Mode != store.ModeTakeover {
				continue
			}
			if engine.Style(d.DeviceID) != takeover.HushNormal {
				xm.WarmHome(ctx)
			}
		}
	}()
	go engine.Refresh(ctx, func() (out []string) {
		devs, _ := st.Devices(ctx)
		for _, d := range devs {
			if d.InAccount && d.Mode == store.ModeTakeover {
				out = append(out, d.DeviceID)
			}
		}
		return out
	})
	go engine.RecoverVolumes(ctx) // a crash mid-takeover must not leave a speaker muted
	lib := library.New(cfg.MusicDir, st, log)
	lib.SetThumbs(filepath.Join(cfg.DataDir, "thumbs")) // small covers of the music folder
	fn, err := feiniu.NewManager(filepath.Join(private, "feiniu.json"))
	if err != nil {
		return err
	}
	lib.Remote = fn
	// 飞牛应用包没有音乐文件夹；容器里只有真挂进来的 /music 才算。
	lib.FolderBlock = library.FolderCheck(cfg.MusicDir, os.Getenv("TRACKFERRY_PACKAGED") != "")
	streams.RemotePrefix = library.RemotePrefix
	streams.Remote = func(rel string) (stream.Opener, string) {
		t, ok := lib.ByPath(rel)
		if !ok || !fn.Ready() {
			return nil, ""
		}
		ext := t.Format
		if ext == "alac" {
			ext = "m4a"
		}
		return func(ctx context.Context, rng string) (*http.Response, error) { return fn.Open(ctx, t.GUID, rng) }, "." + ext
	}
	streams.Transcode = func(ctx context.Context, rel string, kbps int, w io.Writer) error {
		t, ok := lib.ByPath(rel)
		if !ok || !fn.Ready() {
			return errors.New("飞牛音乐里没有这首歌，或者没连上")
		}
		short, err := fn.MP3(ctx, t.GUID, kbps, t.SampleRate, w)
		if err == nil && short > 0 {
			log.Info("转码　飞牛转成 MP3，飞牛不给最后一段，结尾短一点", "歌", t.Title, "码率", kbps, "短了秒", fmt.Sprintf("%.1f", short.Seconds()))
		}
		return err
	}
	go fn.Run(ctx)
	go lib.Run(ctx)
	client := online.Client()
	netease := &online.Netease{Client: client, File: filepath.Join(private, "netease.json")}
	if err := netease.Load(); err != nil {
		log.Warn("网易云　登录记录读不出来，按没登录处理")
	}
	go netease.Run(ctx)
	// A server set in the page wins over the environment: it is the one the owner last chose.
	if f, ok := online.LoadLx(filepath.Join(private, "lx.json")); ok {
		cfg.Lx = config.LxConfig{URL: f.URL, User: f.User, Password: f.Password}
	}

	set := []online.Source{&online.Kuwo{Client: client}, &online.Kugou{Client: client}, &online.Migu{Client: client}, netease}
	if cfg.Lx.Ready() {
		// The server is usually on this network: its own client may reach it, and follow the
		// redirect to a platform address while its cache is cold.
		set = append(set, &online.Lx{BaseURL: cfg.Lx.URL, User: cfg.Lx.User, Password: cfg.Lx.Password,
			Client: online.ClientForServer(cfg.Lx.URL)})
		log.Info("洛雪　已配置", "地址", cfg.Lx.URL, "账号", cfg.Lx.User)
	}
	sources := online.New(log, client, set...)
	// Online songs once shown stay playable by their key: across restarts, and long after the search.
	sources.Remember = func(songs map[string]online.Saved) {
		rows := make(map[string]string, len(songs))
		for k, v := range songs {
			if b, err := json.Marshal(v); err == nil {
				rows[k] = string(b)
			}
		}
		if err := st.RememberOnline(context.Background(), rows); err != nil {
			log.Warn("音源　搜到的歌没记下来", "原因", err)
		}
	}
	sources.Recall = func(key string) (online.Saved, bool) {
		var saved online.Saved
		row, ok, err := st.RecallOnline(context.Background(), key)
		if err != nil || !ok || json.Unmarshal([]byte(row), &saved) != nil {
			return online.Saved{}, false
		}
		return saved, true
	}
	router := &routing.Router{Library: lib, Online: sources, Log: log, Openable: streams.Openable}
	covers := netcover.New(filepath.Join(cfg.DataDir, "netcovers"), client)
	filler := fill.New(lib, st, sources, log)
	go filler.Run(ctx)
	router.LoadSettings(ctx, st)
	kept, err := openCache(cfg.DataDir, cacheLimit(ctx, st), log)
	if err != nil {
		log.Warn("缓存　打不开，这次不用", "原因", err)
	} else {
		router.Cached = kept.Find
	}
	speakerName := func(id string) string {
		d, err := st.Device(ctx, id)
		if err != nil {
			return ""
		}
		if d.Alias != "" {
			return d.Alias
		}
		return d.Name
	}
	dispatcher := &takeover.Dispatcher{Live: hub, Name: speakerName, Engine: engine, Store: st, Router: router, Streams: streams, Log: log, SilentWhenMissing: true,
		// Lossless songs reach it as MP3 when it is set so, or is a model known to stay silent on
		// them. What cannot be converted (no ffmpeg, not 飞牛's) is played as it is.
		MP3: func(id string) bool {
			d, err := st.Device(context.Background(), id)
			return err == nil && xiaomi.WantsMP3(d.Hardware, d.MP3, d.MP3Off)
		},
		Allowed: func(id string) bool {
			name := speakerName(id)
			return name != "" && cfg.TakeoverAllowed(name)
		},
		Online: func(ctx context.Context, key string) (*routing.Route, error) {
			if router.Online == nil {
				return nil, errors.New("在线音源没有开")
			}
			f, err := router.Online.Take(ctx, key)
			if err != nil {
				return nil, err
			}
			return routing.FromOnline(f), nil
		},
		Open: func(rt *routing.Route) stream.Opener {
			if kept == nil {
				return sources.Opener(rt.Found())
			}
			return kept.Opener(rt.Found(), sources.Opener(rt.Found()))
		},
		Keep: func(rt *routing.Route) {
			if kept == nil {
				return
			}
			defer logx.Recover(log, "缓存")
			kctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			defer cancel()
			if err := kept.Keep(kctx, rt.Found(), rt.Asked(), sources.Opener(rt.Found())); err != nil && ctx.Err() == nil {
				log.Warn("缓存　没有存下", "音频", rt.Label(), "原因", err) // the error may carry the address
			}
		}}
	obs := observe.New(xm, st, log, observe.DefaultIntervalMS*time.Millisecond)
	obs.Apply(observe.LoadPrefs(ctx, st))
	obs.Live = hub
	dispatcher.Favorite = func(ctx context.Context, id int64, on bool) error {
		_, err := lib.SetFavorite(ctx, id, on)
		return err
	}
	router.Lists = fn
	dispatcher.Next, dispatcher.Put = router.Next, router.Put
	dispatcher.Random = func(n int) []int64 { return takeover.Following(ctx, st, lib, n) }
	played := func(dev, title, artist string, track int64) {
		dispatcher.Drop(dev) // a song sent by hand ends a list
		dispatcher.Remember(dev, title, artist, track)
	}
	obs.Follows = dispatcher.Follows
	obs.OnCommand(dispatcher.OnCommand)
	obs.OnOther = func(id string, r xiaomi.Record) {
		if slices.Contains(r.AnswerTypes, "AUDIO") {
			dispatcher.Forget(id)
		}
		if intent.Volume(r.Query) {
			go engine.Turned(ctx, id)
		}
		engine.Hear(id, takeover.Heard{Stop: intent.Silences(r.Query), Audio: slices.Contains(r.AnswerTypes, "AUDIO"), Answer: utf8.RuneCountInString(r.Answer)})
	}
	voiceAI, err := aimode.New(filepath.Join(private, "ai-mode.json"), xm, streams, st.Device)
	if err != nil {
		log.Warn("AI 问答　私有配置无法读取")
	} else {
		voiceAI.Idle = engine.WhileIdle
		voiceAI.InterruptVoice = engine.InterruptVoice
		engine.BeforeStart = voiceAI.Stop
		obs.OnDialogue = voiceAI.Accept
		obs.DialogueListening = voiceAI.Listening
	}
	checker := update.New(repo, version, cfg.UpdateCheck, log)
	if err := checker.LoadProxy(filepath.Join(private, "update_proxy")); err != nil {
		log.Warn("更新　保存的代理地址不能用", "原因", "格式不对或读不出来")
	}
	restart := make(chan struct{})
	// The image with ffmpeg is updated by pulling it: its binary is not among the Release files.
	checker.Image = os.Getenv("TRACKFERRY_IMAGE")
	// 由系统包分发时（飞牛的 fpk、以后的 deb），升级归包管理器：这里只负责发现新版本并说出来。
	checker.Packaged = os.Getenv("TRACKFERRY_PACKAGED") != ""
	if runtime.GOOS == "linux" && checker.Image != "ffmpeg" && !checker.Packaged {
		checker.Installer = &update.Installer{Data: cfg.DataDir, Backup: st.Backup, Restart: func() { close(restart) }}
	}
	checker.SetTVDir(filepath.Join(update.Dir(cfg.DataDir), "tv"))
	go checker.Run(ctx)
	atHome := home.New(home.Source{Hub: hub, Devices: st.Devices, Pending: st.PendingVolumes, Status: xm.PlayStatus,
		Colors: func(ctx context.Context, id string) []string {
			resp, err := fn.Cover(ctx, id, "160")
			if err != nil {
				return nil
			}
			defer resp.Body.Close()
			pic, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
			if err != nil {
				return nil
			}
			return home.Colors(pic)
		}}, log, home.DefaultCadence)
	go atHome.Run(ctx)
	tvEndpoint := listenTV(cfg.TVListen, private, st, log)
	options := api.Options{
		Config: cfg, DeployURL: deployURL, Store: st, Token: token, SetupCodePath: setupCodePath, LxFile: filepath.Join(private, "lx.json"), Packaged: os.Getenv("TRACKFERRY_PACKAGED") != "", AI: voiceAI,
		Build: api.Build{Version: version, Commit: commit}, Boot: boot,
		Xiaomi: xm, Observer: obs, Engine: engine, Stream: streams, Library: lib, NetCovers: covers, Fill: filler, Cache: kept, Router: router, Feiniu: fn, Netease: netease, Comments: &comments.Service{Client: client}, Live: hub, Home: atHome, Played: played, Dispatcher: dispatcher, Web: webui.Handler(), Log: log, Update: checker, SetupLog: showCode,
	}
	if tvEndpoint != nil {
		defer tvEndpoint.Close()
		options.TV = tvEndpoint.pairer
	}
	if tvEndpoint != nil {
		options.Remote = tvEndpoint.pairer.Remote
	} else {
		options.Remote = tv.NewRemote()
	}
	if cfg.Cast {
		options.Cast = &cast.Manager{Remote: options.Remote, Log: log, Setting: st.Setting, SetSetting: st.SetSetting,
			Prepare: func(ctx context.Context, ref tv.Ref) (cast.Media, error) {
				if streams.Ready() != nil {
					return cast.Media{}, errors.New("还没设置 TRACKFERRY_URL，设备取不到歌")
				}
				if ref.ID > 0 {
					t, ok := lib.Track(ref.ID)
					if !ok {
						return cast.Media{}, errors.New("曲库里没有这首歌了")
					}
					d := time.Duration(t.DurationMS) * time.Millisecond
					h, err := streams.Song(t.Path, strings.Trim(t.Artist+" - "+t.Title, " -"), d)
					if err != nil {
						return cast.Media{}, err
					}
					return cast.Media{URL: h.URL, Type: stream.TypeOf(h.URL), Title: t.Title, Artist: t.Artist, Album: t.Album, Duration: d}, nil
				}
				rt, err := dispatcher.Online(ctx, ref.Online)
				if err != nil {
					return cast.Media{}, err
				}
				d := time.Duration(rt.DurationMS) * time.Millisecond
				// Unprobed audio announces itself by its bytes; the rest is MP3 as announced.
				ctype := ""
				if f := rt.Found(); f == nil || !f.Unprobed {
					ctype = "audio/mpeg"
				}
				h, err := streams.Proxy(dispatcher.Open(rt), rt.Label(), d, ctype)
				if err != nil {
					return cast.Media{}, err
				}
				c := rt.Found().Candidate
				return cast.Media{URL: h.URL, Type: "audio/mpeg", Title: c.Title, Artist: c.Artist, Album: c.Album, Duration: d}, nil
			}}
		go options.Cast.Run(ctx)
	}
	if voiceAI != nil {
		voiceAI.EnableMusic(&aimode.MusicTools{
			Store: st, Router: router, Dispatcher: dispatcher, Remote: options.Remote,
			Cast: options.Cast, Streams: streams, TV: options.TV != nil,
		})
	}
	go obs.Run(ctx)
	srv := api.New(options)
	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second, // /stream/ extends its own deadline
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	if len(cfg.Legacy) > 0 {
		log.Warn("配置　config.yaml 里的 devices 已不使用，音箱在管理页设置")
	}
	or := func(yes bool, a, b string) string {
		if yes {
			return a
		}
		return b
	}
	address := cfg.PublicBaseURL
	if address == "" {
		address = "没有设置，音箱取不到歌"
	}
	logx.Banner(os.Stdout, fmt.Sprintf("TrackFerry %s（%s）已启动", version, commit),
		logx.Row{Name: "地址", Value: address},
		logx.Row{Name: "小米账号", Value: or(xm.Status().Linked, "已关联", "未关联")},
		logx.Row{Name: "飞牛音乐", Value: or(fn.Linked(), "已连接", "未连接")},
		logx.Row{Name: "接管", Value: or(len(cfg.TakeoverSpeakers) == 0, "没有放行", or(slices.Contains(cfg.TakeoverSpeakers, "*"), "所有音箱可选", fmt.Sprintf("放行 %d 项", len(cfg.TakeoverSpeakers))))},
		logx.Row{Name: "数据", Value: cfg.DataDir},
		logx.Row{Name: "检查更新", Value: or(cfg.UpdateCheck, "开", "关")})
	if firstCode != "" {
		showCode(firstCode)
	}
	srv.MarkReady()
	if tvEndpoint != nil {
		stopTV := tvEndpoint.serve(ctx, srv.TVHandler(), log)
		defer stopTV()
	}
	time.AfterFunc(update.Settle, func() {
		if err := update.Confirm(cfg.DataDir, version); err != nil {
			log.Warn("更新　没能记下这一版运行正常", "原因", err)
		}
	})

	var again error
	errc := make(chan error, 1)
	go func() { errc <- httpSrv.Serve(ln) }()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	case <-restart:
		again = errRestart
		stop() // everything else ends too
	}
	log.Info("停止　正在收尾")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Warn("停止　有连接没有收尾", "原因", err)
	}
	log.Info("停止　完成")
	return again
}

// runRelay is the whole of the relay container (compose.yaml).
func runRelay() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	target := os.Getenv("TRACKFERRY_RELAY_TARGET")
	if target == "" {
		target = "127.0.0.1:5667"
	}
	return relay.Serve(ctx, relay.Socket, target, newLog())
}

// setupCode shows the code of an install without a password:
// docker exec trackferry /trackferry setup-code
func setupCode() error {
	ctx := context.Background()
	cfg, err := config.Load(configPath())
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "trackferry.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	if _, err := st.AdminCredential(ctx); err == nil {
		fmt.Println("管理密码已经设置过，直接登录。忘记密码：docker exec trackferry /trackferry reset-admin")
		return nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	code, err := auth.LoadOrCreateSetupCode(filepath.Join(cfg.DataDir, "private", "setup_code"))
	if err != nil {
		return err
	}
	logx.SetupCode(os.Stdout, code, cfg.PublicBaseURL)
	return nil
}

// resetAdmin clears the admin password so it can be set again with a fresh setup code.
// Run it inside the container: docker exec trackferry /trackferry reset-admin
func resetAdmin() error {
	ctx := context.Background()
	cfg, err := config.Load(configPath())
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "trackferry.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.ResetAdmin(ctx); err != nil {
		return err
	}
	path := filepath.Join(cfg.DataDir, "private", "setup_code")
	_ = os.Remove(path)
	code, err := auth.LoadOrCreateSetupCode(path)
	if err != nil {
		return err
	}
	fmt.Println("管理密码已清除，所有浏览器已退出登录。")
	logx.SetupCode(os.Stdout, code, cfg.PublicBaseURL)
	return nil
}

// healthcheck is the container probe: liveness of the local HTTP server only.
func healthcheck() error {
	cfg, err := config.Load(configPath())
	if err != nil {
		return err
	}
	local, err := cfg.LocalURL()
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(local + "/healthz/live")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("live check: HTTP %d", resp.StatusCode)
	}
	return nil
}

// cacheLimit is the cache's limit in MB as set on the settings page.
func cacheLimit(ctx context.Context, st *store.Store) int {
	v, err := st.Setting(ctx, api.SettingCache)
	if n, e := strconv.Atoi(v); err == nil && e == nil && cache.Valid(n) {
		return n
	}
	return cache.DefaultMB
}
