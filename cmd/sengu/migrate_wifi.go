package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// The saved Wi-Fi networks of the old system, with their passwords, as
// NetworkManager keyfiles: what `sengu migrate` puts in the archive's
// manifest (wifi/*.nmconnection, 0600) and `sengu restore --only network`
// writes to Sengu's /etc/NetworkManager/system-connections, which Sengu
// keeps on the persistent partition (94_sengu_state.yaml). Only Wi-Fi:
// wired profiles are bound to the old machine's cards, and VPNs and
// enterprise Wi-Fi to certificate files the archive does not carry.

// Where the old system keeps them. Ubuntu's desktop keeps NetworkManager's
// connections in netplan and renders them under /run; Omarchy uses iwd.
// Variables for the tests.
var (
	migrateNMDirs = []string{"/etc/NetworkManager/system-connections", "/run/NetworkManager/system-connections"}
	migrateIwdDir = "/var/lib/iwd"
	// migrateNetplanDir is netplan's configuration. Ubuntu's desktop
	// keeps NetworkManager's connections there and renders them under
	// /run, which a live system reading the old disk does not have.
	migrateNetplanDir = "/etc/netplan"
	// restoreNMDir is where a restore writes them on Sengu.
	restoreNMDir = "/etc/NetworkManager/system-connections"
)

// manifestWifiDir is the manifest folder of the Wi-Fi networks.
const manifestWifiDir = "wifi"

// wifiNet is one saved network, as a keyfile.
type wifiNet struct {
	SSID    string
	Keyfile string
}

// keyfile is a NetworkManager keyfile (an ini file), keeping the order.
type keyfile struct {
	sections []string
	keys     map[string][]string // section -> "key=value" lines
}

func parseKeyfile(s string) keyfile {
	k := keyfile{keys: map[string][]string{}}
	sec := ""
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		switch {
		case t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ";"):
		case strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]"):
			sec = t[1 : len(t)-1]
			if _, ok := k.keys[sec]; !ok {
				k.sections = append(k.sections, sec)
				k.keys[sec] = nil
			}
		default:
			k.keys[sec] = append(k.keys[sec], t)
		}
	}
	return k
}

func (k keyfile) get(sec, key string) string {
	for _, l := range k.keys[sec] {
		if a, b, ok := strings.Cut(l, "="); ok && strings.TrimSpace(a) == key {
			return strings.TrimSpace(b)
		}
	}
	return ""
}

func (k *keyfile) drop(sec string, keys ...string) {
	var out []string
	for _, l := range k.keys[sec] {
		a, _, _ := strings.Cut(l, "=")
		if !contains(keys, strings.TrimSpace(a)) {
			out = append(out, l)
		}
	}
	k.keys[sec] = out
}

func (k keyfile) String() string {
	var b strings.Builder
	for i, sec := range k.sections {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[%s]\n", sec)
		for _, l := range k.keys[sec] {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// wifiSection is the keyfile's Wi-Fi section: [wifi], or its old name.
func (k keyfile) wifiSection() string {
	if _, ok := k.keys["802-11-wireless"]; ok {
		return "802-11-wireless"
	}
	return "wifi"
}

// keyfileSSID is the network's name: the ssid key, which is text or a list
// of bytes ("72;111;109;101;").
func keyfileSSID(k keyfile) string {
	s := k.get(k.wifiSection(), "ssid")
	if strings.HasSuffix(s, ";") {
		var b []byte
		for _, n := range strings.Split(strings.TrimSuffix(s, ";"), ";") {
			var v int
			if _, err := fmt.Sscan(n, &v); err != nil || v < 0 || v > 255 {
				return s
			}
			b = append(b, byte(v))
		}
		return string(b)
	}
	return s
}

// nmWifi reads a NetworkManager keyfile. ok false: not Wi-Fi. A reason:
// Wi-Fi that is not carried.
func nmWifi(content string) (w wifiNet, reason string, ok bool) {
	k := parseKeyfile(content)
	t := k.get("connection", "type")
	if t != "wifi" && t != "802-11-wireless" {
		return w, "", false
	}
	w.SSID = keyfileSSID(k)
	if w.SSID == "" {
		w.SSID = k.get("connection", "id")
	}
	for _, sec := range []string{"802-1x"} {
		for _, l := range k.keys[sec] {
			_, v, _ := strings.Cut(l, "=")
			v = strings.TrimSpace(v)
			if strings.HasPrefix(v, "/") || strings.HasPrefix(v, "file://") {
				return w, "it needs certificate files; set it up again on Sengu", true
			}
		}
	}
	// Bound to the old machine: its card's name and address, and its
	// user names.
	k.drop("connection", "interface-name", "permissions", "timestamp")
	k.drop(k.wifiSection(), "mac-address", "seen-bssids", "mac-address-blacklist", "mac-address-denylist")
	w.Keyfile = k.String()
	return w, "", true
}

// iwdWifi reads an iwd network file: its name is the SSID (or "=" and the
// SSID in hex), .psk with a passphrase or key, or .open.
func iwdWifi(name, content string) (w wifiNet, reason string, ok bool) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if ext != ".psk" && ext != ".open" && ext != ".8021x" {
		return w, "", false
	}
	w.SSID = base
	if strings.HasPrefix(base, "=") {
		b, err := hex.DecodeString(base[1:])
		if err != nil {
			return w, "", false
		}
		w.SSID = string(b)
	}
	if ext == ".8021x" {
		return w, "it is enterprise Wi-Fi; set it up again on Sengu", true
	}
	k := parseKeyfile(content)
	psk := k.get("Security", "Passphrase")
	if psk == "" {
		psk = k.get("Security", "PreSharedKey") // 64 hex digits; NetworkManager takes it as psk
	}
	if ext == ".psk" && psk == "" {
		return w, "iwd has no password for it", true
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[connection]\nid=%s\nuuid=%s\ntype=wifi\n", oneLine(w.SSID), newUUID())
	if k.get("Settings", "AutoConnect") == "false" {
		b.WriteString("autoconnect=false\n")
	}
	fmt.Fprintf(&b, "\n[wifi]\nmode=infrastructure\nssid=%s\n", keyfileSSIDValue(w.SSID))
	if k.get("Settings", "Hidden") == "true" {
		b.WriteString("hidden=true\n")
	}
	if ext == ".psk" {
		fmt.Fprintf(&b, "\n[wifi-security]\nkey-mgmt=wpa-psk\npsk=%s\n", psk)
	}
	b.WriteString("\n[ipv4]\nmethod=auto\n\n[ipv6]\nmethod=auto\n")
	w.Keyfile = b.String()
	return w, "", true
}

// netplanWifi reads the Wi-Fi networks of a netplan file: each access
// point of each wifis entry, as a keyfile. Ubuntu's NetworkManager writes
// one file per connection, with the password in auth.password; enterprise
// networks (auth with a method or certificates) are listed as not carried.
func netplanWifi(b []byte) (nets []wifiNet, reasons []string) {
	var doc struct {
		Network struct {
			Wifis map[string]struct {
				AccessPoints map[string]struct {
					Hidden bool `yaml:"hidden"`
					Auth   struct {
						KeyManagement string `yaml:"key-management"`
						Password      string `yaml:"password"`
						Method        string `yaml:"method"`
						CACert        string `yaml:"ca-certificate"`
						ClientCert    string `yaml:"client-certificate"`
					} `yaml:"auth"`
					Password string `yaml:"password"` // netplan's short form
				} `yaml:"access-points"`
			} `yaml:"wifis"`
		} `yaml:"network"`
	}
	if yaml.Unmarshal(b, &doc) != nil {
		return nil, nil
	}
	ifaces := make([]string, 0, len(doc.Network.Wifis))
	for k := range doc.Network.Wifis {
		ifaces = append(ifaces, k)
	}
	sort.Strings(ifaces)
	for _, iface := range ifaces {
		aps := doc.Network.Wifis[iface].AccessPoints
		ssids := make([]string, 0, len(aps))
		for s := range aps {
			ssids = append(ssids, s)
		}
		sort.Strings(ssids)
		for _, ssid := range ssids {
			ap := aps[ssid]
			w := wifiNet{SSID: ssid}
			psk := ap.Auth.Password
			if psk == "" {
				psk = ap.Password
			}
			km := strings.ToLower(ap.Auth.KeyManagement)
			switch {
			case ap.Auth.Method != "" || ap.Auth.CACert != "" || ap.Auth.ClientCert != "" || km == "eap" || km == "802.1x":
				nets, reasons = append(nets, w), append(reasons, "it is enterprise Wi-Fi; set it up again on Sengu")
				continue
			case km == "sae":
				// WPA3: NetworkManager's key-mgmt is sae.
			case psk == "" && km != "" && km != "none":
				nets, reasons = append(nets, w), append(reasons, "there is no password for it")
				continue
			}
			var k strings.Builder
			fmt.Fprintf(&k, "[connection]\nid=%s\nuuid=%s\ntype=wifi\n\n[wifi]\nmode=infrastructure\nssid=%s\n", oneLine(ssid), newUUID(), keyfileSSIDValue(ssid))
			if ap.Hidden {
				k.WriteString("hidden=true\n")
			}
			if psk != "" {
				mgmt := "wpa-psk"
				if km == "sae" {
					mgmt = "sae"
				}
				fmt.Fprintf(&k, "\n[wifi-security]\nkey-mgmt=%s\npsk=%s\n", mgmt, oneLine(psk))
			}
			k.WriteString("\n[ipv4]\nmethod=auto\n\n[ipv6]\nmethod=auto\n")
			w.Keyfile = k.String()
			nets, reasons = append(nets, w), append(reasons, "")
		}
	}
	return nets, reasons
}

// keyfileSSIDValue writes an SSID for a keyfile: as text when it is plain,
// else as its bytes.
func keyfileSSIDValue(s string) string {
	plain := s != ""
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == ';' || r == '\\' || r > 0x7e {
			plain = false
		}
	}
	if plain && strings.TrimSpace(s) == s {
		return s
	}
	var b strings.Builder
	for _, c := range []byte(s) {
		fmt.Fprintf(&b, "%d;", c)
	}
	return b.String()
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// oldWifi are the old system's saved Wi-Fi networks, one per SSID
// (NetworkManager's first), and the ones that are not carried with why.
func oldWifi() (nets []wifiNet, skipped []string) {
	seen := map[string]bool{}
	add := func(w wifiNet, reason string) {
		if w.SSID == "" || seen[w.SSID] {
			return
		}
		seen[w.SSID] = true
		if reason != "" {
			skipped = append(skipped, fmt.Sprintf("%s: %s", w.SSID, reason))
			return
		}
		nets = append(nets, w)
	}
	for _, dir := range migrateNMDirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*"))
		sort.Strings(files)
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			if w, reason, ok := nmWifi(string(b)); ok {
				add(w, reason)
			}
		}
	}
	files, _ := filepath.Glob(filepath.Join(migrateNetplanDir, "*.yaml"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		ws, reasons := netplanWifi(b)
		for i, w := range ws {
			add(w, reasons[i])
		}
	}
	files, _ = filepath.Glob(filepath.Join(migrateIwdDir, "*"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if w, reason, ok := iwdWifi(filepath.Base(f), string(b)); ok {
			add(w, reason)
		}
	}
	return nets, skipped
}

// wifiFileName is a network's file in the manifest's wifi folder.
func wifiFileName(i int, ssid string) string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, ssid)
	if len(name) > 40 {
		name = name[:40]
	}
	return fmt.Sprintf("%02d-%s.nmconnection", i+1, name)
}

// restoreWifi writes the archive's networks (files in dir) into Sengu's
// NetworkManager folder, as root's 0600 files, and has NetworkManager read
// them. A network with the SSID of one Sengu has already (joined in the
// installer or Sengu Welcome) is left out.
func (r *restorer) restoreWifi(files []string) {
	have := map[string]bool{}
	existing, _ := filepath.Glob(filepath.Join(restoreNMDir, "*"))
	for _, f := range existing {
		if b, err := os.ReadFile(f); err == nil {
			if w, _, ok := nmWifi(string(b)); ok {
				have[w.SSID] = true
			}
		}
	}
	if err := os.MkdirAll(restoreNMDir, 0o700); err != nil {
		r.failed = append(r.failed, "the Wi-Fi networks: "+err.Error())
		return
	}
	added := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			r.failed = append(r.failed, fmt.Sprintf("the Wi-Fi network in %s: %v", filepath.Base(f), err))
			continue
		}
		w, _, ok := nmWifi(string(b))
		if !ok {
			continue
		}
		if have[w.SSID] {
			fmt.Fprintf(r.stdout, "The Wi-Fi network %s is already set up here; kept as it is.\n", w.SSID)
			continue
		}
		dst := filepath.Join(restoreNMDir, "migrated-"+filepath.Base(f))
		if exists(dst) {
			continue
		}
		if err := writeSecret(dst, strings.TrimSuffix(string(b), "\n")); err != nil {
			r.failed = append(r.failed, fmt.Sprintf("the Wi-Fi network %s: %v", w.SSID, err))
			continue
		}
		_ = os.Chown(dst, 0, 0)
		have[w.SSID] = true
		added++
	}
	if added > 0 {
		cmd := sysCommand("nmcli", "connection", "reload")
		cmd.Stdout, cmd.Stderr = nil, nil
		if err := cmd.Run(); err != nil {
			fmt.Fprintln(r.stdout, "NetworkManager reads the Wi-Fi networks at the next restart.")
		}
	}
}
