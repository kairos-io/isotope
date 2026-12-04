package flatpak

import "strings"

// ValidAppID reports whether id is a valid Flatpak application ID, as
// flatpak's own name check has it: at most 255 bytes, at least three
// dot-separated elements, none empty or starting with a digit, made of
// [A-Za-z0-9_], and "-" allowed only in the last element.
func ValidAppID(id string) bool {
	if id == "" || len(id) > 255 {
		return false
	}
	parts := strings.Split(id, ".")
	if len(parts) < 3 {
		return false
	}
	for i, p := range parts {
		if p == "" || (p[0] >= '0' && p[0] <= '9') {
			return false
		}
		for _, r := range p {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			case r == '-' && i == len(parts)-1:
			default:
				return false
			}
		}
	}
	return true
}
