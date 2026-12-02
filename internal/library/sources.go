package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// The library has two sources, 飞牛音乐 and the music folder. Each has a switch kept in the
// database, so it survives a reload, a restart and another device. The rules:
//   - both may be off: the library is then empty;
//   - they never serve together: 飞牛音乐 on keeps the folder off;
//   - 飞牛音乐 can be on only while an account is linked; linking turns it on;
//   - the folder can be on only where a music folder was really handed in (see FolderAllowed).
const (
	SettingFeiniuOn = "library.feiniu"
	SettingFolderOn = "library.folder"
)

// Sources is what the switches say, and what each of them may do now.
type Sources struct {
	Feiniu        bool   `json:"feiniu"`         // 飞牛音乐 provides the library
	Folder        bool   `json:"folder"`         // the music folder provides it
	Linked        bool   `json:"linked"`         // an account of 飞牛音乐 is linked
	FolderAllowed bool   `json:"folder_allowed"` // the folder may be switched on at all
	FolderWhy     string `json:"folder_why,omitempty"`
}

// Why the folder may not be switched on.
const (
	FolderPackaged  = "packaged"   // the 飞牛 app package: it has no folder to mount
	FolderNotDocker = "not_docker" // not the Docker image: there is no compose to mount a folder with
	FolderMissing   = "missing"    // Docker, but nothing mounted at the music directory
)

// Sources reads the switches. A switch never set follows the old behaviour: 飞牛音乐 when it
// is linked, else the folder.
func (l *Library) Sources(ctx context.Context) Sources {
	s := Sources{Linked: l.Remote != nil && l.Remote.Linked()}
	if l.FolderBlock != nil {
		s.FolderWhy = l.FolderBlock()
	}
	s.FolderAllowed = s.FolderWhy == ""
	fv, _ := l.st.Setting(ctx, SettingFeiniuOn)
	dv, _ := l.st.Setting(ctx, SettingFolderOn)
	s.Feiniu = s.Linked && strings.TrimSpace(fv) != "off"
	s.Folder = s.FolderAllowed && !s.Feiniu && strings.TrimSpace(dv) != "off"
	return s
}

// ErrSourceRule is a switch the rules do not allow; its text is for the page.
type ErrSourceRule string

func (e ErrSourceRule) Error() string { return string(e) }

// SetFeiniu switches 飞牛音乐. On turns the folder off; off leaves the folder off too, so
// switching off never starts reading a folder nobody asked for.
func (l *Library) SetFeiniu(ctx context.Context, on bool) error {
	if on && (l.Remote == nil || !l.Remote.Linked()) {
		return ErrSourceRule("还没连上飞牛音乐，先填账号连一次。")
	}
	if err := l.st.SetSetting(ctx, SettingFeiniuOn, onOff(on)); err != nil {
		return err
	}
	if on {
		if err := l.st.SetSetting(ctx, SettingFolderOn, "off"); err != nil {
			return err
		}
	}
	l.Restart()
	return nil
}

// SetFolder switches the music folder. It refuses while 飞牛音乐 serves, and where no folder
// was handed in.
func (l *Library) SetFolder(ctx context.Context, on bool) error {
	if on {
		s := l.Sources(ctx)
		switch {
		case s.FolderWhy == FolderPackaged:
			return ErrSourceRule("飞牛应用包装的没有音乐文件夹，曲库请用飞牛音乐。")
		case s.FolderWhy == FolderNotDocker:
			return ErrSourceRule("音乐文件夹只在 Docker 部署里能用。")
		case !s.FolderAllowed:
			return ErrSourceRule("还没有把音乐目录挂进来，先在 compose.yaml 里挂上再打开。")
		case s.Feiniu:
			return ErrSourceRule("飞牛音乐正在提供曲库，先把它关掉。")
		}
	}
	if err := l.st.SetSetting(ctx, SettingFolderOn, onOff(on)); err != nil {
		return err
	}
	l.Restart()
	return nil
}

// Linked is called after an account of 飞牛音乐 is linked: it takes over, the folder steps
// aside.
func (l *Library) Linked(ctx context.Context) error {
	if err := l.st.SetSetting(ctx, SettingFeiniuOn, "on"); err != nil {
		return err
	}
	if err := l.st.SetSetting(ctx, SettingFolderOn, "off"); err != nil {
		return err
	}
	l.Restart()
	return nil
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// FolderCheck is the usual FolderBlock. The folder may be switched on only in the Docker
// image, and only when compose really mounts something at the music directory (the image
// ships /music empty, and that empty directory must not pass for a folder the user mounted).
// The 飞牛 app package never has one; neither has a bare binary.
func FolderCheck(dir string, packaged bool) func() string {
	return func() string {
		switch {
		case packaged:
			return FolderPackaged
		case !InDocker():
			return FolderNotDocker
		case dir == "":
			return FolderMissing
		}
		if _, err := os.Stat(dir); err != nil || !Mounted(dir) {
			return FolderMissing
		}
		return ""
	}
}

// InDocker reports whether this is the Docker image: the image sets TRACKFERRY_DOCKER; Docker
// itself leaves /.dockerenv, which also covers images built from older Dockerfiles.
func InDocker() bool {
	if os.Getenv("TRACKFERRY_DOCKER") != "" {
		return true
	}
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

// Mounted reports whether something is mounted at path or under it (several folders may be
// mounted as /music/A, /music/B), from /proc/self/mountinfo. Where that cannot be read it
// reports false: nothing proves a mount.
func Mounted(path string) bool {
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return false
	}
	return mountedIn(string(raw), path)
}

// mountedIn reads mountinfo text: the fifth field of each line is the mount point.
func mountedIn(mountinfo, path string) bool {
	want, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	want = filepath.Clean(want)
	for _, line := range strings.Split(mountinfo, "\n") {
		if f := strings.Fields(line); len(f) >= 5 && (f[4] == want || strings.HasPrefix(f[4], want+"/")) {
			return true
		}
	}
	return false
}
