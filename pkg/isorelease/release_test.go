package isorelease

import "testing"

// The tags release.yml pushes; Sengu System computes the same ones.
func TestLineTag(t *testing.T) {
	for _, c := range []struct{ flavor, line, want string }{
		{"sway", GPUFull, "sway-v1.0.0"},
		{"sway", GPUVM, "sway-v1.0.0"},
		{"cosmic", LineUKI, "cosmic-uki-v1.0.0"},
		{FlavorServer, GPUVM, "server-v1.0.0"},
		{FlavorServer, LineUKI, "server-uki-v1.0.0"},
		{FlavorAgent, LineUKI, "agent-v1.0.0"},
	} {
		if got := LineTag(c.flavor, c.line, "v1.0.0"); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.flavor, c.line, got, c.want)
		}
	}
}

// A desktop installed from a vm ISO (up to v0.3.3) upgrades to the full
// image; only the agent stays on the vm line.
func TestLine(t *testing.T) {
	for _, c := range []struct {
		rel  Release
		want string
	}{
		{Release{Flavor: "sway", GPU: GPUVM}, GPUFull},
		{Release{Flavor: "sway", GPU: GPUFull}, GPUFull},
		{Release{Flavor: "sway"}, GPUFull},
		{Release{Flavor: FlavorServer, GPU: GPUFull}, GPUFull},
		{Release{Flavor: FlavorAgent, GPU: GPUVM}, GPUVM},
		{Release{Flavor: "niri", GPU: GPUVM, TrustedBoot: true}, LineUKI},
	} {
		if got, want := c.rel.Image(), c.want; c.rel.GPU == GPUVM && !c.rel.TrustedBoot {
			if got != GPUVM {
				t.Errorf("%+v: Image %q, want vm", c.rel, got)
			}
		} else if got != want {
			t.Errorf("%+v: Image %q, want %q", c.rel, got, want)
		}
		if got := c.rel.Line(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.rel, got, c.want)
		}
		if c.rel.Flavor == "sway" && c.rel.ImageRepo == "" {
			r := c.rel
			r.ImageRepo = "ghcr.io/kairos-io/sengu"
			if got := r.ImageFor("v1.0.0"); got != "ghcr.io/kairos-io/sengu:sway-v1.0.0" {
				t.Errorf("%+v: ImageFor %q", c.rel, got)
			}
		}
	}
}

func TestIsTag(t *testing.T) {
	for s, want := range map[string]bool{"v1.2.3": true, "v1.2.3-rc1": true, "1.2.3": true, "latest": false, "v1.2": false} {
		if IsTag(s) != want {
			t.Errorf("IsTag(%q) = %v", s, !want)
		}
	}
}
