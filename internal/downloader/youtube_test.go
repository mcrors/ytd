package downloader_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/mcrors/ytd/internal/downloader"
	"github.com/mcrors/ytd/internal/format"
)

func fakeCmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	// Re-invoke the test binary in helper mode.
	// The `--` ensures everything after it is NOT parsed as go test flags.
	cmd := exec.CommandContext(ctx, os.Args[0],
		append([]string{"-test.run=TestHelperProcess", "--"}, args...)...)

	cmd.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS=1")
	return cmd
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}

	// Start with all args, then skip until the `--` separator.
	args := os.Args[1:]
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}

	// Download mode is identified by -o, the output template flag.
	if slices.Contains(args, "-o") {
		fakeDownloadProgress(args)
		os.Exit(0)
	}

	output, ok := os.LookupEnv("FAKE_YTDLP_STDOUT")
	if !ok {
		fmt.Println("error: couldn't find FAKE_YTDLP_STDOUT in env")
	}

	// Now `args` contains exactly what your code passed: e.g. ["--no-warning","--print","%(channel)s",url]
	for i, a := range args {
		if a == "--print" && i+1 < len(args) && args[i+1] == "%(channel)s" {
			fmt.Fprintln(os.Stdout, output)
			os.Exit(0)
		}
	}

	fmt.Fprintln(os.Stderr, "unexpected arguments:", args)
	os.Exit(2)
}

// fakeProgressPercents are the values fakeDownloadProgress reports, and the
// source of the expectations in TestDownload_ReportsIncrementalProgress.
var fakeProgressPercents = []string{"0.0", "12.5", "37.1", "68.9", "94.2", "100.0"}

// fakeDownloadProgress mimics how real yt-dlp reports download progress.
//
// The real binary separates progress updates with a carriage return so each
// one overwrites the last in a terminal, and switches to newlines only when
// --newline is passed. Measured on yt-dlp 2026.08.19, a download emits six
// carriage returns and five newlines, and every one of those newlines belongs
// to a non-progress line.
//
// That matters because a reader splitting on \n alone sees every progress
// update as a single token, which does not arrive until the download ends.
// Reproducing the behaviour here is what makes the test meaningful.
func fakeDownloadProgress(args []string) {
	sep := "\r"
	if slices.Contains(args, "--newline") {
		sep = "\n"
	}

	fmt.Print("[download] Destination: /tmp/fake.mp4\n")
	for _, pct := range fakeProgressPercents {
		fmt.Printf("[download] %s%% of 29.14KiB at Unknown B/s ETA Unknown%s", pct, sep)
	}
	if sep == "\r" {
		// Real yt-dlp terminates the overwritten progress run with a newline.
		fmt.Print("\n")
	}
}

var mockedYtDlp = downloader.NewYouTube(
	"test-yt-dlp",
	fakeCmd,
	func(file string) (string, error) { return "/tmp/yt-dlp", nil },
)

var getChannelTests = []struct {
	name   string
	output string
	want   string
}{
	{"normal", "Flo Woelki", "Flo Woelki"},
	{"spaces", "  Flo Woelki  ", "Flo Woelki"},
	{"new lines", "Flo Woelki\n\n", "Flo Woelki"},
}

func TestGetChannel_ParsesOutput(t *testing.T) {
	for _, tt := range getChannelTests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv("FAKE_YTDLP_STDOUT", tt.output)
			got, err := mockedYtDlp.GetChannel(context.Background(), "https://x")
			if err != nil {
				t.Fatalf("err: %v", err)
			}
			if got != tt.want {
				t.Errorf("wanted: %s, got: %s", tt.want, got)
			}
		})
	}
}

func TestGetChannel_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping network-dependent integration test in -short")
	}

	yt := downloader.NewYouTube("yt-dlp", exec.CommandContext, exec.LookPath)
	url := "https://www.youtube.com/watch?v=c8H0w4yBL10"
	want := "Flo Woelki"

	got, err := yt.GetChannel(context.Background(), url)

	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if got == "" {
		t.Fatalf("empty channel name")
	}
	if want != got {
		t.Errorf("wanted: %s, got: %s", want, got)
	}
}

// A download must report progress as it happens, not once at the end. Before
// --newline was passed, yt-dlp's carriage-return-separated output reached
// bufio.Scanner as one token, so onProgress fired a single time with the
// first percentage in the blob and the UI bar never moved.
func TestDownload_ReportsIncrementalProgress(t *testing.T) {
	var got []int
	err := mockedYtDlp.Download(
		context.Background(),
		"https://example.com/video",
		t.TempDir(),
		"out",
		format.FormatBest,
		func(pct int) { got = append(got, pct) },
	)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}

	want := []int{0, 12, 37, 68, 94, 100}
	if !slices.Equal(got, want) {
		t.Errorf("progress updates: got %v, want %v", got, want)
	}
}
