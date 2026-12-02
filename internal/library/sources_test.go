package library

import (
	"context"
	"errors"
	"testing"
)

func TestSourceSwitches(t *testing.T) {
	ctx := context.Background()
	l, _ := newLib(t, map[string][]byte{"a/甲 - 歌.mp3": id3("歌", "甲")})
	f := &fakeRemote{songs: nil}
	l.Remote = f

	// 从没设过：没连飞牛就读文件夹。
	if s := l.Sources(ctx); s.Feiniu || !s.Folder {
		t.Fatalf("default: %+v", s)
	}
	if err := l.Scan(ctx); err != nil || l.Size() != 1 {
		t.Fatal(err, l.Size())
	}

	// 两个都关：曲库空，但文件夹里读过的还在库里，再打开立刻回来。
	if err := l.SetFolder(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := l.Scan(ctx); err != nil || l.Size() != 0 {
		t.Fatal("off must empty the library", err, l.Size())
	}
	if err := l.Load(ctx); err != nil || l.Size() != 0 {
		t.Fatal("off must survive a reload", err, l.Size())
	}
	var rule ErrSourceRule
	if err := l.SetFeiniu(ctx, true); !errors.As(err, &rule) {
		t.Fatal("飞牛 cannot be on while not linked", err)
	}
	if err := l.SetFolder(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := l.Load(ctx); err != nil || l.Size() != 1 {
		t.Fatal("back on", err, l.Size())
	}

	// 连上飞牛：飞牛开，文件夹自动关，并且不允许再打开。
	f.linked = true
	if err := l.Linked(ctx); err != nil {
		t.Fatal(err)
	}
	if s := l.Sources(ctx); !s.Feiniu || s.Folder {
		t.Fatalf("linked: %+v", s)
	}
	if err := l.SetFolder(ctx, true); !errors.As(err, &rule) {
		t.Fatal("folder must be refused while 飞牛 serves", err)
	}
	// 关掉飞牛（账号还连着）：两个都关；之后文件夹可以打开。
	if err := l.SetFeiniu(ctx, false); err != nil {
		t.Fatal(err)
	}
	if s := l.Sources(ctx); s.Feiniu || s.Folder || !s.Linked {
		t.Fatalf("feiniu off: %+v", s)
	}
	if err := l.SetFolder(ctx, true); err != nil {
		t.Fatal(err)
	}
	if s := l.Sources(ctx); s.Feiniu || !s.Folder {
		t.Fatalf("folder on: %+v", s)
	}
	// 再开飞牛：文件夹让位。
	if err := l.SetFeiniu(ctx, true); err != nil {
		t.Fatal(err)
	}
	if s := l.Sources(ctx); !s.Feiniu || s.Folder {
		t.Fatalf("feiniu back: %+v", s)
	}

	// 应用包：文件夹永远不能开。
	f.linked = false
	l.FolderBlock = func() string { return FolderPackaged }
	if s := l.Sources(ctx); s.Folder || s.FolderAllowed || s.FolderWhy != FolderPackaged {
		t.Fatalf("packaged: %+v", s)
	}
	if err := l.SetFolder(ctx, true); !errors.As(err, &rule) {
		t.Fatal("packaged must refuse the folder", err)
	}
}

func TestFolderCheck(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TRACKFERRY_DOCKER", "")
	if got := FolderCheck(dir, true)(); got != FolderPackaged {
		t.Fatalf("packaged: %q", got)
	}
	if !InDocker() {
		if got := FolderCheck(dir, false)(); got != FolderNotDocker {
			t.Fatalf("bare binary: %q", got)
		}
	}
	t.Setenv("TRACKFERRY_DOCKER", "1")
	if got := FolderCheck(dir+"/nope", false)(); got != FolderMissing {
		t.Fatalf("docker, no dir: %q", got)
	}
	if got := FolderCheck(dir, true)(); got != FolderPackaged {
		t.Fatalf("packaged wins: %q", got)
	}

	info := "36 35 98:0 / / rw - overlay overlay rw\n" +
		"40 36 0:44 /vol1/1000/Music /music ro - ext4 /dev/sda1 ro\n" +
		"41 36 0:45 /vol2/Live /music2/现场 ro - ext4 /dev/sdb1 ro\n"
	for path, want := range map[string]bool{"/music": true, "/music/": true, "/music2": true, "/mus": false, "/data": false} {
		if got := mountedIn(info, path); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}

func TestFindNamed(t *testing.T) {
	ctx := context.Background()
	l, _ := newLib(t, map[string][]byte{"a/甲 - 歌.mp3": id3("歌", "陈奕迅"), "b/乙 - 曲.mp3": id3("曲", "陈绮贞"), "c/丙.mp3": id3("丙", "林俊杰")})
	if err := l.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	artists, albums := l.FindNamed("陈", 10)
	if len(artists) != 2 || albums == nil {
		t.Fatalf("陈: %+v %+v", artists, albums)
	}
	if artists, _ := l.FindNamed("陈 迅", 10); len(artists) != 1 || artists[0].Name != "陈奕迅" {
		t.Fatalf("every word must hold: %+v", artists)
	}
	if artists, _ := l.FindNamed("  ", 10); len(artists) != 0 {
		t.Fatal("blank finds nothing")
	}
}
