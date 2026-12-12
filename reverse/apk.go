package reverse

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"unicode/utf16"
)

// Component is an Android app component from the manifest.
type Component struct {
	Type       string   `json:"type"` // activity | service | receiver | provider
	Name       string   `json:"name"`
	Exported   bool     `json:"exported"`
	Why        string   `json:"why,omitempty"` // why it counts as exported
	Permission string   `json:"permission,omitempty"`
	Actions    []string `json:"actions,omitempty"`
	Schemes    []string `json:"schemes,omitempty"` // deep-link schemes/hosts
}

// APKInfo is what was learned from an Android package.
type APKInfo struct {
	Package     string            `json:"package"`
	VersionName string            `json:"version_name"`
	VersionCode string            `json:"version_code"`
	MinSDK      string            `json:"min_sdk"`
	TargetSDK   string            `json:"target_sdk"`
	Permissions []string          `json:"permissions"`
	Flags       map[string]string `json:"flags"`
	Components  []Component       `json:"components"`
	NativeLibs  []string          `json:"native_libs"`
	Frameworks  []string          `json:"frameworks"`
	DexFiles    int               `json:"dex_files"`
	Classes     int               `json:"classes"`
	Signed      bool              `json:"signed"`
	Manifest    string            `json:"manifest_xml"`
	Findings    []string          `json:"findings"`
}

// ArchiveInfo describes a ZIP-based archive (JAR, WAR, generic ZIP).
type ArchiveInfo struct {
	Entries   int      `json:"entries"`
	MainClass string   `json:"main_class,omitempty"`
	Classes   int      `json:"classes"`
	Packages  []string `json:"top_packages,omitempty"`
	Notable   []string `json:"notable_files"`
	Members   []string `json:"members"`
}

var riskyPermissions = map[string]bool{
	"android.permission.READ_SMS": true, "android.permission.SEND_SMS": true, "android.permission.RECEIVE_SMS": true,
	"android.permission.READ_CONTACTS": true, "android.permission.RECORD_AUDIO": true, "android.permission.CAMERA": true,
	"android.permission.ACCESS_FINE_LOCATION": true, "android.permission.READ_CALL_LOG": true, "android.permission.SYSTEM_ALERT_WINDOW": true,
	"android.permission.REQUEST_INSTALL_PACKAGES": true, "android.permission.BIND_ACCESSIBILITY_SERVICE": true,
	"android.permission.READ_EXTERNAL_STORAGE": true, "android.permission.WRITE_EXTERNAL_STORAGE": true, "android.permission.MANAGE_EXTERNAL_STORAGE": true,
	"android.permission.QUERY_ALL_PACKAGES": true, "android.permission.READ_PHONE_STATE": true,
}

func readMember(f *zip.File, limit int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, limit))
}

// ZipMember extracts one member of a ZIP-based file.
func ZipMember(data []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == name {
			return readMember(f, MaxFileSize)
		}
	}
	return nil, fmt.Errorf("no member %q", name)
}

func analyzeZip(r *Report, data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	names := map[string]*zip.File{}
	for _, f := range zr.File {
		names[f.Name] = f
	}
	if mf, ok := names["AndroidManifest.xml"]; ok {
		r.Format, r.Kind = "APK", "Android application"
		return analyzeAPK(r, zr, mf)
	}
	a := &ArchiveInfo{Entries: len(zr.File), Notable: []string{}, Members: []string{}}
	pk := map[string]int{}
	for _, f := range zr.File {
		n := f.Name
		if len(a.Members) < 400 {
			a.Members = append(a.Members, n)
		}
		low := strings.ToLower(n)
		switch {
		case strings.HasSuffix(low, ".class"):
			a.Classes++
			if parts := strings.Split(n, "/"); len(parts) > 2 {
				pk[parts[0]+"."+parts[1]]++
			}
		case strings.HasSuffix(low, ".properties") || strings.HasSuffix(low, ".yml") || strings.HasSuffix(low, ".yaml") ||
			strings.HasSuffix(low, ".xml") || strings.HasSuffix(low, ".json") || strings.HasSuffix(low, ".conf") ||
			strings.HasSuffix(low, ".pem") || strings.HasSuffix(low, ".key") || strings.HasSuffix(low, ".jks") || strings.HasSuffix(low, ".env"):
			if len(a.Notable) < 80 {
				a.Notable = append(a.Notable, n)
			}
		case strings.HasSuffix(low, ".jar") || strings.HasSuffix(low, ".so") || strings.HasSuffix(low, ".dll") || strings.HasSuffix(low, ".exe"):
			if len(a.Notable) < 80 {
				a.Notable = append(a.Notable, n)
			}
		}
	}
	for p, c := range pk {
		a.Packages = append(a.Packages, fmt.Sprintf("%s (%d)", p, c))
	}
	sort.Strings(a.Packages)
	if len(a.Packages) > 30 {
		a.Packages = a.Packages[:30]
	}
	if mf, ok := names["META-INF/MANIFEST.MF"]; ok {
		if b, err := readMember(mf, 64<<10); err == nil {
			for _, line := range strings.Split(string(b), "\n") {
				if k, v, ok := strings.Cut(strings.TrimSpace(line), ":"); ok && strings.EqualFold(k, "Main-Class") {
					a.MainClass = strings.TrimSpace(v)
				}
			}
		}
	}
	switch {
	case names["WEB-INF/web.xml"] != nil:
		r.Format, r.Kind = "WAR", "Java web application"
	case a.Classes > 0 || names["META-INF/MANIFEST.MF"] != nil:
		r.Format, r.Kind = "JAR", "Java archive"
	default:
		r.Kind = "ZIP archive"
	}
	if a.Classes > 0 {
		r.Language = "Java / JVM"
		r.Notes = append(r.Notes, "Decompile the classes with CFR, Procyon or JD-GUI for source.")
	}
	r.Archive = a
	// strings from text-like members
	var vals []string
	for _, n := range a.Notable {
		if f := names[n]; f != nil && f.UncompressedSize64 < 2<<20 {
			if b, err := readMember(f, 2<<20); err == nil {
				for _, s := range ExtractStrings(b, 6, 5000) {
					vals = append(vals, s.Value)
				}
			}
		}
	}
	r.Interesting = Classify(vals, 60)
	return nil
}

func analyzeAPK(r *Report, zr *zip.Reader, manifest *zip.File) error {
	info := &APKInfo{Permissions: []string{}, Flags: map[string]string{}, Components: []Component{}, NativeLibs: []string{}, Frameworks: []string{}, Findings: []string{}}
	r.APK = info
	r.Language = "Java / Kotlin (Dalvik)"
	raw, err := readMember(manifest, 8<<20)
	if err != nil {
		return err
	}
	doc, err := ParseAXML(raw)
	if err != nil {
		info.Findings = append(info.Findings, "Could not decode AndroidManifest.xml: "+err.Error())
	} else {
		info.Manifest = doc.XML()
		fillManifest(info, doc)
	}
	var dexStrs []string
	fw := map[string]bool{}
	for _, f := range zr.File {
		n := f.Name
		switch {
		case strings.HasPrefix(n, "classes") && strings.HasSuffix(n, ".dex"):
			info.DexFiles++
			if b, err := readMember(f, 128<<20); err == nil {
				s, c := dexStrings(b)
				info.Classes += c
				dexStrs = append(dexStrs, s...)
			}
		case strings.HasPrefix(n, "lib/") && strings.HasSuffix(n, ".so"):
			info.NativeLibs = append(info.NativeLibs, n)
			base := path.Base(n)
			switch {
			case base == "libflutter.so" || base == "libapp.so":
				fw["Flutter (Dart code is in libapp.so; use blutter or reFlutter)"] = true
			case base == "libreactnativejni.so" || base == "libhermes.so":
				fw["React Native"] = true
			case base == "libunity.so" || base == "libil2cpp.so":
				fw["Unity (IL2CPP: use Il2CppDumper)"] = true
			case base == "libmonodroid.so":
				fw["Xamarin / .NET MAUI (assemblies are .NET: use ILSpy)"] = true
			}
		case n == "assets/index.android.bundle":
			fw["React Native (JavaScript bundle in assets/index.android.bundle)"] = true
		case strings.HasPrefix(n, "assets/www/"):
			fw["Cordova / Ionic (web app in assets/www)"] = true
		case strings.HasPrefix(n, "assemblies/") || strings.HasSuffix(n, ".dll"):
			fw["Xamarin / .NET MAUI (assemblies are .NET: use ILSpy)"] = true
		case strings.HasPrefix(n, "META-INF/") && (strings.HasSuffix(n, ".RSA") || strings.HasSuffix(n, ".DSA") || strings.HasSuffix(n, ".EC")):
			info.Signed = true
		}
	}
	for f := range fw {
		info.Frameworks = append(info.Frameworks, f)
	}
	sort.Strings(info.Frameworks)
	sort.Strings(info.NativeLibs)
	if !info.Signed {
		info.Findings = append(info.Findings, "No v1 (JAR) signature files; the APK may use v2+ signing only, or be unsigned.")
	}
	r.Interesting = Classify(dexStrs, 80)
	r.Notes = append(r.Notes, fmt.Sprintf("%d DEX file(s), %d classes, %d native libraries", info.DexFiles, info.Classes, len(info.NativeLibs)))
	r.Notes = append(r.Notes, "Decompile DEX to Java with jadx for full source. Native .so files can be extracted and analyzed here.")
	return nil
}

func fillManifest(info *APKInfo, doc *AXMLDoc) {
	target := 0
	for _, el := range doc.Elements {
		a := el.Attrs
		switch el.Name {
		case "manifest":
			info.Package, info.VersionName, info.VersionCode = a["package"], a["versionName"], a["versionCode"]
		case "uses-sdk":
			info.MinSDK, info.TargetSDK = a["minSdkVersion"], a["targetSdkVersion"]
			fmt.Sscanf(info.TargetSDK, "%d", &target)
		case "uses-permission", "uses-permission-sdk-23":
			if p := a["name"]; p != "" {
				info.Permissions = append(info.Permissions, p)
			}
		case "application":
			for _, k := range []string{"debuggable", "allowBackup", "usesCleartextTraffic", "networkSecurityConfig", "testOnly", "requestLegacyExternalStorage"} {
				if v, ok := a[k]; ok {
					info.Flags[k] = v
				}
			}
		}
	}
	// components with their intent filters
	for i, el := range doc.Elements {
		switch el.Name {
		case "activity", "activity-alias", "service", "receiver", "provider":
		default:
			continue
		}
		c := Component{Type: strings.TrimSuffix(el.Name, "-alias"), Name: el.Attrs["name"], Permission: el.Attrs["permission"]}
		if strings.HasPrefix(c.Name, ".") {
			c.Name = info.Package + c.Name
		}
		hasFilter := false
		for j := i + 1; j < len(doc.Elements) && doc.Elements[j].Depth > el.Depth; j++ {
			sub := doc.Elements[j]
			switch sub.Name {
			case "intent-filter":
				hasFilter = true
			case "action":
				c.Actions = append(c.Actions, sub.Attrs["name"])
			case "data":
				if s := sub.Attrs["scheme"]; s != "" {
					h := sub.Attrs["host"]
					c.Schemes = append(c.Schemes, s+"://"+h+sub.Attrs["pathPrefix"]+sub.Attrs["path"])
				}
			}
		}
		switch v, set := el.Attrs["exported"]; {
		case set && v == "true":
			c.Exported, c.Why = true, "android:exported=\"true\""
		case set:
		case hasFilter && (target == 0 || target < 31):
			c.Exported, c.Why = true, "has an intent filter and no android:exported (implicitly exported before API 31)"
		case c.Type == "provider" && target > 0 && target < 17:
			c.Exported, c.Why = true, "providers are exported by default before API 17"
		}
		info.Components = append(info.Components, c)
	}
	// findings
	if info.Flags["debuggable"] == "true" {
		info.Findings = append(info.Findings, "android:debuggable=\"true\": anyone with USB access can attach a debugger and run code as the app.")
	}
	if info.Flags["allowBackup"] != "false" {
		info.Findings = append(info.Findings, "Backups are allowed (android:allowBackup not false): app data can be pulled with adb backup on older Android versions.")
	}
	if info.Flags["usesCleartextTraffic"] == "true" {
		info.Findings = append(info.Findings, "android:usesCleartextTraffic=\"true\": plain HTTP is allowed.")
	}
	if info.Flags["testOnly"] == "true" {
		info.Findings = append(info.Findings, "android:testOnly=\"true\": a test build.")
	}
	exp := 0
	for _, c := range info.Components {
		if c.Exported && c.Permission == "" && !isLauncher(c) {
			exp++
		}
	}
	if exp > 0 {
		info.Findings = append(info.Findings, fmt.Sprintf("%d exported component(s) without a permission: test them for intent injection, deep-link abuse and data exposure.", exp))
	}
	for _, p := range info.Permissions {
		if riskyPermissions[p] {
			info.Findings = append(info.Findings, "Sensitive permission: "+p)
		}
	}
}

func isLauncher(c Component) bool {
	for _, a := range c.Actions {
		if a == "android.intent.action.MAIN" {
			return true
		}
	}
	return false
}

// ── DEX ──────────────────────────────────────────────────────────────────────

func uleb(b []byte, i int) (uint32, int) {
	var v uint32
	for s := uint(0); i < len(b) && s < 35; s += 7 {
		c := b[i]
		i++
		v |= uint32(c&0x7f) << s
		if c < 0x80 {
			break
		}
	}
	return v, i
}

// dexStrings reads the string table of a DEX file; it also returns the class count.
func dexStrings(b []byte) ([]string, int) {
	if len(b) < 0x70 || !bytes.HasPrefix(b, []byte("dex\n")) {
		return nil, 0
	}
	n := int(binary.LittleEndian.Uint32(b[0x38:]))
	off := int(binary.LittleEndian.Uint32(b[0x3c:]))
	classes := int(binary.LittleEndian.Uint32(b[0x60:]))
	out := make([]string, 0, min(n, 200000))
	for i := 0; i < n && i < 400000; i++ {
		p := off + i*4
		if p+4 > len(b) {
			break
		}
		so := int(binary.LittleEndian.Uint32(b[p:]))
		if so >= len(b) {
			continue
		}
		_, j := uleb(b, so)
		end := bytes.IndexByte(b[j:], 0)
		if end < 0 {
			continue
		}
		if end > 0 && end < 4096 {
			out = append(out, string(b[j:j+end])) // MUTF-8: ASCII-compatible for what we classify
		}
	}
	return out, classes
}

// ── Android binary XML ───────────────────────────────────────────────────────

// AXMLElement is one start tag of a decoded binary XML document.
type AXMLElement struct {
	Name  string
	Depth int
	Attrs map[string]string
	order []string
}

// AXMLDoc is a decoded binary XML document.
type AXMLDoc struct {
	Elements []AXMLElement
	ends     []int // depth after each end tag, interleaved for XML rendering
	events   []axmlEvent
}

type axmlEvent struct {
	start bool
	idx   int
	name  string
}

var androidAttrIDs = map[uint32]string{
	0x01010003: "name", 0x01010006: "permission", 0x0101000f: "debuggable", 0x01010010: "exported",
	0x01010018: "authorities", 0x0101001b: "grantUriPermissions", 0x0101020c: "minSdkVersion", 0x01010270: "targetSdkVersion",
	0x0101021b: "versionCode", 0x0101021c: "versionName", 0x01010280: "allowBackup", 0x010104ec: "usesCleartextTraffic",
	0x01010527: "networkSecurityConfig", 0x01010027: "scheme", 0x01010028: "host", 0x0101002a: "path", 0x0101002b: "pathPrefix",
	0x01010272: "testOnly", 0x01010001: "label", 0x01010002: "icon",
}

func readPoolString(b []byte, base, stringsStart uint32, off uint32, utf8 bool) string {
	p := int(base + stringsStart + off)
	if p >= len(b) {
		return ""
	}
	if utf8 {
		// utf16 length (1-2 bytes) then utf8 length (1-2 bytes)
		p++
		if p-1 < len(b) && b[p-1]&0x80 != 0 {
			p++
		}
		if p >= len(b) {
			return ""
		}
		n := int(b[p])
		p++
		if n&0x80 != 0 && p < len(b) {
			n = (n&0x7f)<<8 | int(b[p])
			p++
		}
		if p+n > len(b) {
			return ""
		}
		return string(b[p : p+n])
	}
	if p+2 > len(b) {
		return ""
	}
	n := int(binary.LittleEndian.Uint16(b[p:]))
	p += 2
	if n&0x8000 != 0 && p+2 <= len(b) {
		n = (n&0x7fff)<<16 | int(binary.LittleEndian.Uint16(b[p:]))
		p += 2
	}
	if p+n*2 > len(b) {
		return ""
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[p+i*2:])
	}
	return string(utf16.Decode(u))
}

// ParseAXML decodes Android binary XML (AndroidManifest.xml inside an APK).
func ParseAXML(b []byte) (*AXMLDoc, error) {
	if len(b) < 8 || binary.LittleEndian.Uint16(b) != 0x0003 {
		if bytes.HasPrefix(bytes.TrimSpace(b), []byte("<")) {
			return nil, fmt.Errorf("manifest is plain XML, not binary")
		}
		return nil, fmt.Errorf("not Android binary XML")
	}
	doc := &AXMLDoc{}
	var pool []string
	var resIDs []uint32
	str := func(i uint32) string {
		if int(i) < len(pool) {
			return pool[i]
		}
		return ""
	}
	depth := 0
	p := int(binary.LittleEndian.Uint16(b[2:]))
	for p+8 <= len(b) {
		typ := binary.LittleEndian.Uint16(b[p:])
		hdr := int(binary.LittleEndian.Uint16(b[p+2:]))
		size := int(binary.LittleEndian.Uint32(b[p+4:]))
		if size < 8 || p+size > len(b) {
			break
		}
		switch typ {
		case 0x0001: // string pool
			if p+28 > len(b) {
				break
			}
			count := binary.LittleEndian.Uint32(b[p+8:])
			flags := binary.LittleEndian.Uint32(b[p+16:])
			strStart := binary.LittleEndian.Uint32(b[p+20:])
			utf8 := flags&0x100 != 0
			pool = make([]string, 0, count)
			for i := uint32(0); i < count && p+hdr+int(i)*4+4 <= len(b); i++ {
				off := binary.LittleEndian.Uint32(b[p+hdr+int(i)*4:])
				pool = append(pool, readPoolString(b, uint32(p), strStart, off, utf8))
			}
		case 0x0180: // resource ids
			for i := p + hdr; i+4 <= p+size; i += 4 {
				resIDs = append(resIDs, binary.LittleEndian.Uint32(b[i:]))
			}
		case 0x0102: // start element
			e := p + hdr
			if e+20 > len(b) {
				break
			}
			name := str(binary.LittleEndian.Uint32(b[e+4:]))
			aStart := int(binary.LittleEndian.Uint16(b[e+8:]))
			aSize := int(binary.LittleEndian.Uint16(b[e+10:]))
			aCount := int(binary.LittleEndian.Uint16(b[e+12:]))
			el := AXMLElement{Name: name, Depth: depth, Attrs: map[string]string{}}
			for i := 0; i < aCount; i++ {
				a := e + aStart + i*aSize
				if a+20 > len(b) {
					break
				}
				ni := binary.LittleEndian.Uint32(b[a+4:])
				an := str(ni)
				if an == "" && int(ni) < len(resIDs) {
					an = androidAttrIDs[resIDs[ni]]
				}
				if an == "" {
					an = fmt.Sprintf("attr_%d", ni)
				}
				raw := binary.LittleEndian.Uint32(b[a+8:])
				dtype := b[a+15]
				data := binary.LittleEndian.Uint32(b[a+16:])
				var v string
				switch {
				case raw != 0xffffffff:
					v = str(raw)
				case dtype == 0x03:
					v = str(data)
				case dtype == 0x10:
					v = fmt.Sprintf("%d", int32(data))
				case dtype == 0x11:
					v = fmt.Sprintf("0x%x", data)
				case dtype == 0x12:
					v = map[bool]string{true: "true", false: "false"}[data != 0]
				case dtype == 0x01:
					v = fmt.Sprintf("@0x%08x", data)
				default:
					v = fmt.Sprintf("0x%x", data)
				}
				el.Attrs[an] = v
				el.order = append(el.order, an)
			}
			doc.events = append(doc.events, axmlEvent{start: true, idx: len(doc.Elements)})
			doc.Elements = append(doc.Elements, el)
			depth++
		case 0x0103: // end element
			depth--
			e := p + hdr
			name := ""
			if e+8 <= len(b) {
				name = str(binary.LittleEndian.Uint32(b[e+4:]))
			}
			doc.events = append(doc.events, axmlEvent{name: name})
		}
		p += size
	}
	if len(doc.Elements) == 0 {
		return nil, fmt.Errorf("no elements decoded")
	}
	return doc, nil
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// XML renders the decoded document as indented text XML.
func (d *AXMLDoc) XML() string {
	var b strings.Builder
	depth := 0
	for _, ev := range d.events {
		if ev.start {
			el := d.Elements[ev.idx]
			b.WriteString(strings.Repeat("  ", depth) + "<" + el.Name)
			for _, k := range el.order {
				b.WriteString(" " + k + "=\"" + xmlEscape(el.Attrs[k]) + "\"")
			}
			b.WriteString(">\n")
			depth++
		} else {
			depth--
			if depth < 0 {
				depth = 0
			}
			b.WriteString(strings.Repeat("  ", depth) + "</" + ev.name + ">\n")
		}
		if b.Len() > 512<<10 {
			b.WriteString("…\n")
			break
		}
	}
	return b.String()
}
