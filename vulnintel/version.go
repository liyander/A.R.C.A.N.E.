package vulnintel

import (
	"strconv"
	"strings"
)

// CompareVersions compares two version strings and returns -1, 0 or 1. It
// understands dotted numeric versions with an optional leading "v" and a
// pre-release suffix ("1.2.3-rc1" < "1.2.3"), which covers semver, PEP 440's
// common forms and Go module versions well enough for advisory ranges.
func CompareVersions(a, b string) int {
	an, apre := splitVersion(a)
	bn, bpre := splitVersion(b)
	for i := 0; i < len(an) || i < len(bn); i++ {
		var x, y int
		if i < len(an) {
			x = an[i]
		}
		if i < len(bn) {
			y = bn[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	// Equal numeric parts: a release outranks any pre-release of it.
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	case apre < bpre:
		return -1
	default:
		return 1
	}
}

func splitVersion(v string) ([]int, string) {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexByte(v, '+'); i >= 0 { // build metadata never affects order
		v = v[:i]
	}
	pre := ""
	if i := strings.IndexAny(v, "-_"); i >= 0 {
		pre = v[i+1:]
		v = v[:i]
	}
	var nums []int
	for _, part := range strings.Split(v, ".") {
		// "3rc1" → 3 and pre-release "rc1"
		end := 0
		for end < len(part) && part[end] >= '0' && part[end] <= '9' {
			end++
		}
		n, _ := strconv.Atoi(part[:end])
		nums = append(nums, n)
		if end < len(part) && pre == "" {
			pre = part[end:]
		}
	}
	return nums, pre
}

func pct(f float64) string { return strconv.FormatFloat(f*100, 'f', 1, 64) + "%" }

func trimFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
