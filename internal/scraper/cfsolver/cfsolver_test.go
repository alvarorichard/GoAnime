package cfsolver

import (
	"context"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/alvarorichard/Goanime/v2/internal/scraper/netx"
)

const testUA = "Mozilla/5.0 (iPhone; test)"

// fakeTool writes a stand-in for the cfsolve binary that runs script.
func fakeTool(t *testing.T, script string) *Solver {
	t.Helper()
	// The stand-in is a shell script, which Windows cannot execute. What it
	// stands in for (building argv, parsing output, timeouts) does not depend on
	// the OS and is covered on Linux and macOS.
	if runtime.GOOS == "windows" {
		t.Skip("the fake cfsolve is a shell script")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "challenge")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	prof := filepath.Join(dir, "p.json")
	if err := os.WriteFile(prof, []byte(`{"transport":{"headers":{"User-Agent":"`+testUA+`"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return &Solver{Bin: bin, Profile: prof}
}

func TestSolveChallengeReturnsClearanceAndProfileUA(t *testing.T) {
	// $2 is the run directory, which must not exist yet; echo the page back too.
	s := fakeTool(t, `[ ! -e "$3" ] || exit 9
echo "solving $2" >&2
echo "cf_clearance=abc.def-123"
`)
	res, err := s.SolveChallenge(context.Background(), "https://goyabu.io/", time.Minute, netx.RevealNever)
	if err != nil {
		t.Fatal(err)
	}
	if res.UserAgent != testUA {
		t.Errorf("UA = %q, want the profile's %q", res.UserAgent, testUA)
	}
	if len(res.Cookies) != 1 || res.Cookies[0].Name != "cf_clearance" || res.Cookies[0].Value != "abc.def-123" {
		t.Fatalf("cookies = %+v", res.Cookies)
	}
	if res.Cookies[0].Domain != "goyabu.io" {
		t.Errorf("domain = %q", res.Cookies[0].Domain)
	}
}

func TestSolveChallengeFailures(t *testing.T) {
	for name, script := range map[string]string{
		"nonzero exit":    "echo boom >&2; exit 1",
		"token not clear": "echo 0.turnstile-token",
		"empty output":    "true",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := fakeTool(t, script).SolveChallenge(context.Background(), "https://goyabu.io/", time.Minute, netx.RevealNever); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

func TestSolveChallengeHonorsTimeout(t *testing.T) {
	s := fakeTool(t, "exec sleep 30")
	start := time.Now()
	_, err := s.SolveChallenge(context.Background(), "https://goyabu.io/", 300*time.Millisecond, netx.RevealNever)
	if err == nil || time.Since(start) > 10*time.Second {
		t.Fatalf("err=%v after %v; the solve must be killed at its timeout", err, time.Since(start))
	}
}

func TestDiscoverNeedsABinary(t *testing.T) {
	isolate(t)
	if _, ok := Discover(); ok {
		t.Fatal("discovered a solver with nothing installed")
	}

	s := fakeTool(t, "true")
	t.Setenv(envBin, s.Bin)
	got, ok := Discover()
	if !ok || got.Bin != s.Bin {
		t.Fatalf("Discover = %+v, %v", got, ok)
	}
}

func TestRegisterOnlyWhenInstalled(t *testing.T) {
	t.Cleanup(func() { netx.RegisterChallengeSolver(nil) })
	netx.RegisterChallengeSolver(nil)
	isolate(t)
	if Register() || netx.ChallengeSolverAvailable() {
		t.Fatal("registered without cfsolve installed")
	}
	s := fakeTool(t, "true")
	t.Setenv(envBin, s.Bin)
	if !Register() || !netx.ChallengeSolverAvailable() {
		t.Fatal("not registered although cfsolve is installed")
	}
}

// isolate hides every place a real cfsolve could be found.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv(envBin, "")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())
}

func TestDiscoverFindsBinaryInConfigFolderWithEmbeddedProfile(t *testing.T) {
	isolate(t)
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	dir := filepath.Join(cfg, "goanime", "cfsolve")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	name := "challenge"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, ok := Discover()
	if !ok {
		t.Fatal("a binary in the config folder was not found")
	}
	if filepath.Base(got.Bin) != name {
		t.Errorf("Bin = %q", got.Bin)
	}
	// The profile came from the embedded copy, not from anything the user set up.
	ua, err := got.userAgent()
	if err != nil || !strings.Contains(ua, "iPhone") {
		t.Fatalf("embedded profile unusable: ua=%q err=%v", ua, err)
	}
	for _, f := range []string{"safari-26-ios/answers.json", "safari-26-ios/challenge-page-answers.json"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(got.Profile), f)); err != nil {
			t.Errorf("profile file %s was not unpacked: %v", f, err)
		}
	}
	again, _ := Discover()
	if again.Profile != got.Profile {
		t.Errorf("second unpack moved the profile: %s vs %s", again.Profile, got.Profile)
	}
}

func TestSolveTurnstilePassesTheWidgetAndReturnsTheToken(t *testing.T) {
	out := filepath.Join(t.TempDir(), "args")
	s := fakeTool(t, `printf '%s\n' "$@" > `+out+`
echo "progress" >&2
echo "0.the-token-value"
`)
	tok, err := s.SolveTurnstile(context.Background(), TurnstileRequest{
		PageURL: "https://site.example/filme/1", SiteKey: "0xKEY", Action: "embed_access", CData: "cd-1",
	}, time.Minute)
	if err != nil || tok != "0.the-token-value" {
		t.Fatalf("token = %q, err = %v", tok, err)
	}
	b, _ := os.ReadFile(out)
	got := string(b)
	for _, want := range []string{"--blank-page", "--solve", "--sitekey\n0xKEY", "--action\nembed_access", "--cdata\ncd-1", "https://site.example/filme/1"} {
		if !strings.Contains(got, want) {
			t.Errorf("argv lacks %q:\n%s", want, got)
		}
	}
}

func TestSolveTurnstileFailures(t *testing.T) {
	ctx := context.Background()
	if _, err := fakeTool(t, "true").SolveTurnstile(ctx, TurnstileRequest{PageURL: "https://x.example/"}, time.Minute); err == nil {
		t.Error("a missing sitekey must be refused before running anything")
	}
	r := TurnstileRequest{PageURL: "https://x.example/", SiteKey: "k"}
	for name, script := range map[string]string{"exit": "exit 3", "empty": "true", "clearance not token": "echo cf_clearance=abc"} {
		if _, err := fakeTool(t, script).SolveTurnstile(ctx, r, time.Minute); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestParseClearance(t *testing.T) {
	if v, ok := parseClearance("noise\n  cf_clearance=xyz \n"); !ok || v != "xyz" {
		t.Errorf("got %q %v", v, ok)
	}
	if _, ok := parseClearance("cf_clearance=\n"); ok {
		t.Error("empty value accepted")
	}
	if !strings.Contains(lastLine("a\nb\n"), "b") {
		t.Error("lastLine")
	}
}

// sitekey, action and cData come out of a page the site controls. cfsolve parses
// its argv with options, so a value shaped like one must never reach it.
func TestSolveTurnstileRejectsValuesThatLookLikeOptions(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	s := fakeTool(t, `echo ran > `+ran+`
echo token
`)
	base := TurnstileRequest{PageURL: "https://x.example/", SiteKey: "0xKEY", Action: "act", CData: "cd"}
	for name, mutate := range map[string]func(*TurnstileRequest){
		"sitekey": func(r *TurnstileRequest) { r.SiteKey = "--proxy" },
		"action":  func(r *TurnstileRequest) { r.Action = "-x" },
		"cdata":   func(r *TurnstileRequest) { r.CData = "--fingerprint" },
		"nul":     func(r *TurnstileRequest) { r.CData = "a\x00b" },
	} {
		t.Run(name, func(t *testing.T) {
			r := base
			mutate(&r)
			if _, err := s.SolveTurnstile(context.Background(), r, time.Minute); err == nil {
				t.Fatal("accepted a value that would be read as an option")
			}
			if _, err := os.Stat(ran); err == nil {
				t.Fatal("cfsolve was started with an unsafe argument")
			}
		})
	}
}

// cf_clearance is a Secure cookie and the solve only makes sense against a
// Cloudflare-fronted https site; an http target is refused instead of getting
// a cookie that is not marked Secure.
func TestSolveChallengeNeedsHTTPSAndMarksTheCookie(t *testing.T) {
	s := fakeTool(t, "echo cf_clearance=abc")
	if _, err := s.SolveChallenge(context.Background(), "http://goyabu.io/", time.Minute, netx.RevealNever); err == nil {
		t.Fatal("an http target must be refused")
	}
	res, err := s.SolveChallenge(context.Background(), "https://goyabu.io/", time.Minute, netx.RevealNever)
	if err != nil {
		t.Fatal(err)
	}
	c := res.Cookies[0]
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie = Secure:%v HttpOnly:%v SameSite:%v, want Secure, HttpOnly and Lax", c.Secure, c.HttpOnly, c.SameSite)
	}
	// What matters downstream: the jar still hands it to the site.
	jar, _ := cookiejar.New(nil)
	target, _ := url.Parse("https://goyabu.io/anime/x")
	jar.SetCookies(target, res.Cookies)
	if got := jar.Cookies(target); len(got) != 1 || got[0].Value != "abc" {
		t.Errorf("the jar did not return the clearance: %v", got)
	}
}

// The browser profile is always GoAnime's own embedded copy. A stray variable
// pointing somewhere else must neither redirect it nor disable the solver.
func TestDiscoverIgnoresAForeignProfilePath(t *testing.T) {
	isolate(t)
	s := fakeTool(t, "true")
	t.Setenv(envBin, s.Bin)
	t.Setenv("GOANIME_CFSOLVE_PROFILE", filepath.Join(t.TempDir(), "missing.json"))
	got, ok := Discover()
	if !ok {
		t.Fatal("a stray GOANIME_CFSOLVE_PROFILE disabled the solver")
	}
	if strings.Contains(got.Profile, "missing.json") {
		t.Errorf("profile followed the variable: %s", got.Profile)
	}
}

// A binary from another cfsolve commit than the embedded profile refuses to run
// with a "stored answers name reference build" message; the error must say how
// to fix it and be recognisable with errors.Is.
func TestSolveChallengeProfileMismatchIsActionable(t *testing.T) {
	s := fakeTool(t, `echo "Error: the stored answers name reference build 0c639c, not the embedded a56273" >&2; exit 1`)
	_, err := s.SolveChallenge(context.Background(), "https://goyabu.io/", time.Minute, netx.RevealNever)
	if !errors.Is(err, ErrProfileMismatch) {
		t.Fatalf("want ErrProfileMismatch, got %v", err)
	}
	if !strings.Contains(err.Error(), "get-cfsolve.sh --build") {
		t.Fatalf("error does not say how to fix it: %v", err)
	}
	if _, err := s.SolveTurnstile(context.Background(), TurnstileRequest{PageURL: "https://x.example/", SiteKey: "0x4AAAAAAA"}, time.Minute); !errors.Is(err, ErrProfileMismatch) {
		t.Fatalf("turnstile: want ErrProfileMismatch, got %v", err)
	}

	_, err = fakeTool(t, "echo boom >&2; exit 1").SolveChallenge(context.Background(), "https://goyabu.io/", time.Minute, netx.RevealNever)
	if errors.Is(err, ErrProfileMismatch) {
		t.Fatal("an unrelated failure must not read as a profile mismatch")
	}
}

// A cfsolve an earlier GoAnime left in the config folder must not be used: only
// GOANIME_CFSOLVE_BIN turns the tool on.
func TestRegisterConfiguredNeedsTheVariable(t *testing.T) {
	cfg := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "AppData", "LocalAppData"} {
		t.Setenv(key, cfg)
	}
	t.Cleanup(func() { netx.RegisterChallengeSolver(nil) })
	netx.RegisterChallengeSolver(nil)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "goanime", "cfsolve", localBinaryName(runtime.GOOS))
	if err := os.MkdirAll(filepath.Dir(bin), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv(envBin, "")
	if RegisterConfigured() || netx.ChallengeSolverAvailable() {
		t.Error("a leftover cfsolve was registered without GOANIME_CFSOLVE_BIN")
	}
	t.Setenv(envBin, bin)
	if !RegisterConfigured() || !netx.ChallengeSolverAvailable() {
		t.Error("GOANIME_CFSOLVE_BIN did not register the binary it names")
	}
}
