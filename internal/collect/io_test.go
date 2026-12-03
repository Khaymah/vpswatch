package collect

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestReadNetDev_SkipsVirtualInterfaces(t *testing.T) {
	c, err := ReadNetDev(NewDirSource("testdata/root"))
	if err != nil {
		t.Fatal(err)
	}
	if c.RxBytes != 1020000 || c.TxBytes != 410000 {
		t.Errorf("got %+v", c)
	}
}

func TestReadDiskStats_WholePhysicalDisksOnly(t *testing.T) {
	c, err := ReadDiskStats(NewDirSource("testdata/root"))
	if err != nil {
		t.Fatal(err)
	}
	if c.ReadBytes != 200000*512 || c.WriteBytes != 100000*512 {
		t.Errorf("got %+v", c)
	}
}

func TestReadDisks_RealMountsDedupedByDevice(t *testing.T) {
	stats := map[string]FSStats{
		"/":              {BlockSize: 4096, Blocks: 1000, BlocksFree: 300, BlocksAvail: 250, Files: 100, FilesFree: 40},
		"/srv/bind":      {BlockSize: 4096, Blocks: 1000, BlocksFree: 300, BlocksAvail: 250},
		"/mnt/data disk": {BlockSize: 1024, Blocks: 10, BlocksFree: 10, BlocksAvail: 10},
	}
	disks, err := ReadDisks(NewDirSource("testdata/root"), func(p string) (FSStats, error) {
		st, ok := stats[p]
		if !ok {
			return FSStats{}, errors.New("unexpected statfs " + p)
		}
		return st, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(disks) != 2 || disks[0].Mount != "/" || disks[1].Mount != "/mnt/data disk" {
		t.Fatalf("got %+v", disks)
	}
	root := disks[0]
	if root.TotalBytes != 4096000 || root.UsedBytes != 700*4096 || root.AvailBytes != 250*4096 || root.InodesUsed != 60 {
		t.Errorf("root %+v", root)
	}
	if pct := root.UsedPct(); pct < 73.6 || pct > 73.8 {
		t.Errorf("used pct %v", pct)
	}
}

func TestCollector_NetAndDiskRates(t *testing.T) {
	root := copyTree(t, "testdata/root")
	c := New(NewDirSource(root), Options{StatFS: func(string) (FSStats, error) {
		return FSStats{BlockSize: 4096, Blocks: 100, BlocksFree: 50, BlocksAvail: 50}, nil
	}})
	t0 := time.Unix(1764600000, 0)
	if _, err := c.Collect(t0); err != nil {
		t.Fatal(err)
	}
	rewrite(t, filepath.Join(root, "proc/net/dev"), "eth0: 1000000", "eth0: 3000000")
	rewrite(t, filepath.Join(root, "proc/diskstats"), "vda 9000 10 200000", "vda 9000 10 204000")
	snap, err := c.Collect(t0.Add(2 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if snap.Host.Net.RxBytesPerSec != 1000000 || snap.Host.Net.TxBytesPerSec != 0 {
		t.Errorf("net %+v", snap.Host.Net)
	}
	if snap.Host.DiskIO.ReadBytesPerSec != 4000*512/2 {
		t.Errorf("disk io %+v", snap.Host.DiskIO)
	}
	if len(snap.Host.Disks) == 0 {
		t.Error("disks not collected")
	}
}
