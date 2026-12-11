package updatecheck

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	for _, test := range []struct {
		left, right string
		want        int
	}{
		{"v0.1.3", "0.1.2", 1},
		{"0.1.3", "v0.1.3", 0},
		{"v0.2.0", "v0.10.0", -1},
	} {
		if got := compareVersions(test.left, test.right); got != test.want {
			t.Fatalf("compareVersions(%q, %q) = %d, want %d", test.left, test.right, got, test.want)
		}
	}
}

func TestReleaseDownloadURLRequiresNativeWindowsArchive(t *testing.T) {
	const legacyURL = releaseDownloadPrefix + "v1.5.1/nte-optimizer-mygo-windows.zip"
	const nativeURL = releaseDownloadPrefix + "v1.5.1/nte-optimizer-windows.zip"
	var published release
	if err := json.Unmarshal([]byte(`{"tag_name":"v1.5.1","assets":[{"name":"nte-optimizer-windows.zip","browser_download_url":"`+nativeURL+`"},{"name":"nte-optimizer-mygo-windows.zip","browser_download_url":"`+legacyURL+`"}]}`), &published); err != nil {
		t.Fatal(err)
	}
	if got := nativeReleaseDownloadURL(published); got != nativeURL {
		t.Fatalf("native download = %q, want %q", got, nativeURL)
	}
	published.Assets = published.Assets[1:]
	if got := nativeReleaseDownloadURL(published); got != "" {
		t.Fatalf("release without the expected Windows archive offered %q", got)
	}
}

type releaseTransport func(*http.Request) (*http.Response, error)

func (transport releaseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestCheckNativeRequiresAnEligibleNewerPackage(t *testing.T) {
	const eligible = releaseDownloadPrefix + "v0.2.0/" + nativeWindowsArchive
	for _, test := range []struct {
		name, current, tag, assetURL string
		available, fetched           bool
	}{
		{"stable update", "v0.1.0", "v0.2.0", eligible, true, true},
		{"same version", "v0.2.0", "v0.2.0", eligible, false, true},
		{"development build", "dev", "v0.2.0", eligible, false, false},
		{"missing package", "v0.1.0", "v0.2.0", "", false, true},
		{"wrong package", "v0.1.0", "v0.2.0", releaseDownloadPrefix + "v0.2.0/nte-optimizer-mygo-windows.zip", false, true},
		{"native package from another release", "v0.1.0", "v0.2.0", releaseDownloadPrefix + "v0.1.0/" + nativeWindowsArchive, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fetched := false
			client := &http.Client{Transport: releaseTransport(func(req *http.Request) (*http.Response, error) {
				fetched = true
				if req.URL.String() != latestReleaseURL || req.Method != http.MethodGet {
					t.Fatalf("unexpected request %s %s", req.Method, req.URL)
				}
				payload := `{"tag_name":"` + test.tag + `","assets":[{"name":"` + nativeWindowsArchive + `","browser_download_url":"` + test.assetURL + `"}]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
			})}
			update, err := CheckNative(context.Background(), client, test.current)
			if err != nil || update.Available != test.available || fetched != test.fetched || (test.available && update.DownloadURL != eligible) {
				t.Fatalf("unexpected update %+v, fetched=%t, err=%v", update, fetched, err)
			}
		})
	}
}
