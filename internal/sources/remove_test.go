package sources

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"updeck/internal/model"
)

func item(source, id string, meta map[string]string) model.AppItem {
	return model.AppItem{ID: id, Source: source, Meta: meta}
}

func TestPlanRemove(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "mycli")
	if err := os.WriteFile(bin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "mylink")
	if err := os.Symlink(bin, link); err != nil {
		t.Fatal(err)
	}
	npmDir := filepath.Join(dir, "node_modules", "x")
	if err := os.MkdirAll(npmDir, 0o755); err != nil {
		t.Fatal(err)
	}
	npmBin := filepath.Join(npmDir, "x")
	if err := os.WriteFile(npmBin, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	cli := func(tool, path, remove string) model.AppItem {
		return item("cli", "cli:"+tool, map[string]string{"tool": tool, "bin_path": path, "remove_cmd": remove})
	}

	cases := []struct {
		name string
		it   model.AppItem
		argv []string // nil: not removable
	}{
		{"apt", item("apt", "apt:flameshot", map[string]string{"pkg": "flameshot"}),
			[]string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "remove", "-y", "--", "flameshot"}},
		{"apt bundle", item("apt", "apt:system-bundle", map[string]string{"pkg": "system-bundle"}), nil},
		{"apt denied", item("apt", "apt:sudo", map[string]string{"pkg": "sudo"}), nil},
		{"apt option injection", item("apt", "apt:-x", map[string]string{"pkg": "-x"}), nil},
		{"local-deb", item("local-deb", "script:local-deb:cloudflared", map[string]string{"script_path": "/s/local-deb.sh", "script_item_id": "cloudflared"}),
			[]string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "remove", "-y", "--", "cloudflared"}},
		{"custom script posing as apt", item("apt", "script:apt:x", map[string]string{"script_path": "/s/mine.sh", "pkg": "x"}), nil},
		{"snap", item("snap", "snap:spotify", map[string]string{"pkg": "spotify"}), []string{"snap", "remove", "spotify"}},
		{"snap runtime", item("snap", "snap:core22", map[string]string{"pkg": "core22"}), nil},
		{"bun", item("bun -g", "bun -g:cowsay", map[string]string{"pkg": "cowsay"}), []string{"bun", "remove", "-g", "cowsay"}},
		{"npm", item("npm -g", "npm -g:@a/b", map[string]string{"pkg": "@a/b"}), []string{"npm", "uninstall", "-g", "@a/b"}},
		{"npm itself", item("npm -g", "npm -g:npm", map[string]string{"pkg": "npm"}), nil},
		{"pipx", item("pipx", "pipx:black", map[string]string{"pkg": "black"}), []string{"pipx", "uninstall", "black"}},
		{"uv", item("uv tool", "uv tool:ruff", map[string]string{"pkg": "ruff"}), []string{"uv", "tool", "uninstall", "ruff"}},
		{"fwupd", item("fwupd", "fwupd:x", nil), nil},
		{"self", item("self", "self:updeck", nil), nil},
		{"rustup toolchain", item("cli", "cli:rustup:stable-x86_64", map[string]string{"tool": "rustup"}),
			[]string{"rustup", "toolchain", "uninstall", "stable-x86_64"}},
		{"rustup self", item("cli", "cli:rustup:rustup", map[string]string{"tool": "rustup"}),
			[]string{"rustup", "self", "uninstall", "-y"}},
		{"cli file", cli("mycli", bin, ""), []string{"rm", "-f", "--", bin}},
		{"cli symlink deletes link only", cli("mylink", link, ""), []string{"rm", "-f", "--", link}},
		{"cli managed by npm", cli("x", npmBin, ""), nil},
		{"cli explicit remove", cli("x", npmBin, "x uninstall"), []string{"x", "uninstall"}},
		{"cli shell remove", cli("x", bin, "rm -rf ~/.x"), []string{"bash", "-c", "rm -rf ~/.x"}},
		{"ollama needs remove", cli("ollama", bin, ""), nil},
		{"cli without path", cli("mycli", "", ""), nil},
	}
	for _, c := range cases {
		p, ok := PlanRemove(c.it)
		if ok != (c.argv != nil) || !reflect.DeepEqual(p.Argv, c.argv) {
			t.Errorf("%s: got %q ok=%v, want %q", c.name, p.Argv, ok, c.argv)
		}
	}
}

func TestRunRemoveDeletesOnlyTheLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	p, ok := PlanRemove(item("cli", "cli:link", map[string]string{"tool": "link", "bin_path": link}))
	if !ok {
		t.Fatal("not removable")
	}
	if err := RunRemove(context.Background(), p, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("link still there: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("target gone: %v", err)
	}
}

func TestRemoveCommandShowsShellString(t *testing.T) {
	p := RemovePlan{Argv: []string{"bash", "-c", "rm -rf ~/.x"}}
	if got := p.Command(); got != "rm -rf ~/.x" {
		t.Errorf("got %q", got)
	}
	p.Root = true
	if got := p.Command(); got != "pkexec bash -c 'rm -rf ~/.x'" {
		t.Errorf("root: got %q", got)
	}
}

func TestParseAptSimulation(t *testing.T) {
	out := "Reading package lists...\nRemv foo [1.0]\nRemv libfoo:amd64 [2.0] [bar:amd64 ]\nInst baz (3.0 Ubuntu [amd64])\nConf baz (3.0)\n"
	removed, installed := ParseAptSimulation(out)
	if !reflect.DeepEqual(removed, []string{"foo", "libfoo:amd64"}) || !reflect.DeepEqual(installed, []string{"baz"}) {
		t.Errorf("removed=%q installed=%q", removed, installed)
	}
}

func TestParseCLIConfigRemove(t *testing.T) {
	list, err := ParseCLIConfigJSON([]byte(`[{"bin":"a","remove":" a uninstall "}]`))
	if err != nil || list[0].RemoveCmd != "a uninstall" {
		t.Fatalf("list=%+v err=%v", list, err)
	}
}
