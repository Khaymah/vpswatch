package update

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	ChannelStable = "stable"
	ChannelRC     = "rc"
	ChannelOff    = "off"
	ChannelAuto   = "auto"
)

type Version struct {
	Major, Minor, Patch int
	RC                  int
}

func (v Version) IsRC() bool { return v.RC >= 0 }

func (v Version) Channel() string {
	if v.IsRC() {
		return ChannelRC
	}
	return ChannelStable
}

func (v Version) String() string {
	s := fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.IsRC() {
		s += fmt.Sprintf("-rc.%d", v.RC)
	}
	return s
}

func ParseVersion(tag string) (Version, bool) {
	v := Version{RC: -1}
	rest, ok := strings.CutPrefix(tag, "v")
	if !ok {
		return v, false
	}
	core, pre, hasPre := strings.Cut(rest, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, false
	}
	nums := [3]*int{&v.Major, &v.Minor, &v.Patch}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || strconv.Itoa(n) != p {
			return v, false
		}
		*nums[i] = n
	}
	if hasPre {
		num, ok := strings.CutPrefix(pre, "rc.")
		if !ok {
			return v, false
		}
		n, err := strconv.Atoi(num)
		if err != nil || n < 0 || strconv.Itoa(n) != num {
			return v, false
		}
		v.RC = n
	}
	return v, true
}

func (v Version) Less(o Version) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	if v.Patch != o.Patch {
		return v.Patch < o.Patch
	}
	switch {
	case v.IsRC() && !o.IsRC():
		return true
	case !v.IsRC() && o.IsRC():
		return false
	}
	return v.RC < o.RC
}
