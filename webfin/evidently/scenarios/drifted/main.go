// Scenario drifted: Jellyfin's web app is changed under the routines the way an update
// would change it (the library's "Play All" button is relabelled "Play everything"), and
// put back afterwards. The routines must fail and say where, never give a wrong answer.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"

	"github.com/casaide/boldly-plugins/webfin/evidently/oracle"
)

const relabel = `for f in /jellyfin/jellyfin-web/en-*-json.*.chunk.js; do sed -i 's/"HeaderPlayAll":"%s"/"HeaderPlayAll":"%s"/' "$f"; done`

// drift changes the label in the server's web app, then has the driver's browser drop its
// cached copy of the app and leave it, so the next visit loads the app afresh as it would fetch a real update (whose files have new names). The
// sign-in is kept.
func drift(container, server, from, to string) error {
	if err := exec.Command("docker", "exec", container, "sh", "-c", fmt.Sprintf(relabel, from, to)).Run(); err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(os.Getenv("WEB_STATE"), "profile", "DevToolsActivePort"))
	if err != nil {
		return nil // no browser yet: it will load the new app anyway
	}
	port := strings.SplitN(string(b), "\n", 2)
	a, cancelA := remote.NewAllocator(context.Background(), "ws://127.0.0.1:"+port[0]+"/")
	defer cancelA()
	page, _ := os.ReadFile(filepath.Join(os.Getenv("WEB_STATE"), "page"))
	ctx, cancel := chromedp.NewContext(a, chromedp.WithTargetID(target.ID(page)), chromedp.WithDetachOnCancel())
	defer cancel()
	return chromedp.Do(ctx, chromedp.Navigate("about:blank"), func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		if _, err := cdp.Call(ctx, t, network.ClearBrowserCache, cdp.Empty{}); err != nil {
			return chromedp.Void{}, err
		}
		_, err := cdp.Call(ctx, t, storage.ClearDataForOrigin, storage.ClearDataForOriginParams{Origin: server, StorageTypes: "cache_storage,service_workers"})
		return chromedp.Void{}, err
	})
}

func main() {
	s := oracle.Need()
	box := os.Getenv("JELLYFIN_CONTAINER")
	if box == "" {
		fmt.Println("JELLYFIN_CONTAINER is not set")
		os.Exit(77)
	}
	t, err := oracle.Open()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	if err := drift(box, s.Server, "Play All", "Play everything"); err != nil {
		fmt.Println("could not change the web app:", err)
		os.Exit(77)
	}
	defer drift(box, s.Server, "Play everything", "Play All")
	t.Emit("sim", "fault.drift", map[string]any{"label": "Play All", "now": "Play everything"})
	if err := oracle.Compare(t, s); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
