package inventory

import (
	"reflect"
	"testing"
)

const aaPanelRoot = "testdata/aapanel"

func TestDetectLayout_AAPanel(t *testing.T) {
	l := DetectLayout(DirFS(aaPanelRoot), LayoutOverrides{FileRoots: []string{"/data/"}})
	if l.Panel != PanelAAPanel {
		t.Fatalf("panel %q", l.Panel)
	}
	want := []string{"/etc/nginx/conf.d", "/etc/nginx/sites-enabled", "/www/server/panel/vhost/nginx"}
	if !reflect.DeepEqual(l.NginxConfDirs, want) {
		t.Errorf("nginx dirs %v", l.NginxConfDirs)
	}
	if !reflect.DeepEqual(l.FileRoots, []string{"/data", "/www/backup", "/www/server/data", "/www/wwwlogs", "/www/wwwroot"}) {
		t.Errorf("roots %v", l.FileRoots)
	}
	if !reflect.DeepEqual(l.WatchPaths, []string{"/www/server/panel/vhost", "/www/wwwroot"}) {
		t.Errorf("watch %v", l.WatchPaths)
	}
}

func TestDetectLayout_NoneAndOverrides(t *testing.T) {
	if l := DetectLayout(DirFS(aaPanelRoot), LayoutOverrides{Panel: PanelNone}); l.Panel != PanelNone || len(l.FileRoots) != 0 {
		t.Errorf("panel none %+v", l)
	}
	if l := DetectLayout(DirFS("testdata/root"), LayoutOverrides{}); l.Panel != PanelNone {
		t.Errorf("plain host detected as %q", l.Panel)
	}
	l := DetectLayout(DirFS("testdata/root"), LayoutOverrides{Panel: PanelAAPanel, NginxConfDirs: []string{"/opt/nginx/sites"}})
	if l.Panel != PanelAAPanel || !reflect.DeepEqual(l.NginxConfDirs, []string{"/opt/nginx/sites"}) {
		t.Errorf("forced panel %+v", l)
	}
	if !KnownPanel("aapanel") || KnownPanel("cpanel") {
		t.Error("KnownPanel")
	}
}

func TestVhosts_AAPanelLayout(t *testing.T) {
	l := DetectLayout(DirFS(aaPanelRoot), LayoutOverrides{})
	vs := Vhosts(DirFS(aaPanelRoot), l.NginxConfDirs)
	if len(vs) != 2 {
		t.Fatalf("got %d vhosts: %+v", len(vs), vs)
	}
	var shop = vs[0]
	if len(shop.ServerNames) == 0 || shop.ServerNames[0] != "shop.example.com" {
		shop = vs[1]
	}
	if shop.Root != "/www/wwwroot/shop.example.com" || shop.AccessLog != "/www/wwwlogs/shop.example.com.log" || shop.ErrorLog != "/www/wwwlogs/shop.example.com.error.log" || shop.LastRequestAt.IsZero() {
		t.Errorf("shop %+v", shop)
	}
	if !reflect.DeepEqual(shop.UpstreamPorts, []uint16{3100}) {
		t.Errorf("ports %v", shop.UpstreamPorts)
	}
}
