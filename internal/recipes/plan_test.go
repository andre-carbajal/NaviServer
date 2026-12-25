package recipes

import (
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestBuildPlanResolvesPinnedExecutableArgsEnvironmentAndEndpoints(t *testing.T) {
	revision, err := Parse(minimalV1)
	if err != nil {
		t.Fatal(err)
	}
	document := revision.Document
	document.Platforms = []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "server"), []byte("binary"), 0700); err != nil {
		t.Fatal(err)
	}
	plan, timeout, err := document.BuildPlan(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Executable != filepath.Join(root, "bin", "server") || plan.Directory != root || timeout != 60 || len(plan.Args) != 2 || plan.Args[1] != "25565" || plan.Env["SERVER_MODE"] != "dedicated" || len(plan.Endpoints) != 1 || plan.Endpoints[0].Port != 25565 || plan.Stop.Command != "stop" {
		t.Fatalf("unexpected recipe execution plan: %#v timeout=%d", plan, timeout)
	}
}

func TestBuildPlanRejectsMissingAndEscapingExecutables(t *testing.T) {
	revision, err := Parse(minimalV1)
	if err != nil {
		t.Fatal(err)
	}
	document := revision.Document
	document.Platforms = []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
	if _, _, err := document.BuildPlan(t.TempDir(), nil); err == nil {
		t.Fatal("missing recipe executable accepted")
	}
	if runtime.GOOS == "windows" {
		t.Skip("symlink escape fixture requires Unix symlink support")
	}
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "executable")
	if err := os.WriteFile(outside, []byte("binary"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "bin", "server")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := document.BuildPlan(root, nil); err == nil {
		t.Fatal("recipe executable symlink escaped the instance")
	}
}
