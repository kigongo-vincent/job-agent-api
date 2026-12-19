package formfill

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
)

// UserAgent says plainly that an app is filling in the form.
const UserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/160.0.0.0 Safari/537.36 Njia/1.0 (+https://njia.bvrdesign.africa)"

//go:embed page.js
var script string

// beforePage keeps everything in one tab and answers "are you sure?" boxes,
// which would otherwise freeze the page.
const beforePage = `window.alert=()=>{};window.confirm=()=>true;window.prompt=()=>null;window.open=(u)=>{if(u)location.href=u;return window};window.print=()=>{}`

// Chrome drives a headless Chrome at a DevTools address, such as
// ws://browser:9222.
type Chrome struct {
	URL string
	// Host is this machine's name as the browser sees it. Empty finds it, which
	// works when both are on one network.
	Host string
	// Private lets pages on this machine's network open. Only tests set it.
	Private bool
}

type tab struct {
	ctx    context.Context
	cancel func()
}

func (c *Chrome) Open(ctx context.Context, address string) (Session, error) {
	host, err := c.host(ctx)
	if err != nil {
		return nil, err
	}
	way, err := startProxy(c.Private)
	if err != nil {
		return nil, fmt.Errorf("starting the browser's proxy: %w", err)
	}

	// The caller's deadline applies to each step, not to closing the tab.
	base := context.WithoutCancel(ctx)
	allocator, stopAllocator := remote.NewAllocator(base, c.URL)
	browser, stopBrowser := chromedp.NewContext(allocator)
	t := &tab{cancel: func() {
		stopBrowser()
		stopAllocator()
		way.close()
	}}
	if err := start(ctx, browser, t.cancel); err != nil {
		t.cancel()
		return nil, fmt.Errorf("reaching the browser: %w", err)
	}
	own, stopTab := chromedp.NewContext(browser, chromedp.WithNewBrowserContext(func(p *target.CreateBrowserContextParams) {
		p.ProxyServer = "http://" + net.JoinHostPort(host, way.port())
		// Chrome goes straight to this machine's own addresses unless told not to.
		p.ProxyBypassList = "<-loopback>"
	}))
	stopRest := t.cancel
	t.ctx, t.cancel = own, func() { stopTab(); stopRest() }

	if err := start(ctx, own, t.cancel); err != nil {
		t.cancel()
		return nil, fmt.Errorf("opening a tab: %w", err)
	}
	err = within(ctx, 20*time.Second, own, func(ctx context.Context) error {
		return chromedp.Do(ctx,
			chromedp.Func(func(ctx context.Context, _ *chromedp.Target) error {
				if _, err := chromedp.Call(ctx, emulation.SetUserAgentOverride, emulation.SetUserAgentOverrideParams{UserAgent: UserAgent, AcceptLanguage: "en"}); err != nil {
					return err
				}
				_, err := chromedp.Call(ctx, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: beforePage})
				return err
			}),
			chromedp.EmulateViewport(1280, 1600),
		)
	})
	if err != nil {
		t.Close()
		return nil, fmt.Errorf("setting up the tab: %w", err)
	}
	if err := t.Go(ctx, address); err != nil {
		t.Close()
		return nil, err
	}

	return t, nil
}

// host is the address of this machine on the browser's network.
func (c *Chrome) host(ctx context.Context) (string, error) {
	if c.Host != "" {
		return c.Host, nil
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return "", fmt.Errorf("BROWSER_URL: %w", err)
	}
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return "", fmt.Errorf("reaching the browser: %w", err)
	}
	defer conn.Close()
	host, _, err := net.SplitHostPort(conn.LocalAddr().String())

	return host, err
}

func (t *tab) Close() { t.cancel() }

func (t *tab) Go(ctx context.Context, address string) error {
	err := within(ctx, 45*time.Second, t.ctx, func(ctx context.Context) error {
		res, err := chromedp.RunResponse(ctx, chromedp.Navigate(address))
		if err == nil && res != nil && res.Status >= 400 {
			return fmt.Errorf("%s answered %d", hostOf(address), int(res.Status))
		}
		return err
	})
	if err != nil {
		return err
	}

	return t.settle(ctx)
}

// settle waits until the page stops changing, for forms drawn by scripts.
func (t *tab) settle(ctx context.Context) error {
	const size = `document.readyState + ':' + document.querySelectorAll('input, select, textarea, button, a, iframe').length + ':' + document.body?.innerText.length + ':' + location.href`
	last, still := "", 0
	for range 24 {
		if !pause(ctx, 350*time.Millisecond) {
			return ctx.Err()
		}
		now, err := eval[string](ctx, t, size)
		if err != nil {
			// The page is between two documents.
			last, still = "", 0
			continue
		}
		if now == last {
			still++
		} else {
			last, still = now, 0
		}
		if still >= 3 {
			return nil
		}
	}

	return nil
}

func (t *tab) Read(ctx context.Context) (Page, error) {
	return eval[Page](ctx, t, script+".read()")
}

func (t *tab) Fill(ctx context.Context, answers []Answer) ([]string, error) {
	list, err := json.Marshal(answers)
	if err != nil {
		return nil, err
	}
	left, err := eval[[]string](ctx, t, script+".fill("+string(list)+")")
	if err != nil {
		return nil, err
	}

	return left, t.settle(ctx)
}

func (t *tab) Press(ctx context.Context, id string) error {
	name, err := json.Marshal(id)
	if err != nil {
		return err
	}
	pressed, err := eval[bool](ctx, t, script+".press("+string(name)+")")
	if err != nil {
		return err
	}
	if !pressed {
		return errors.New("the button is gone")
	}

	return t.settle(ctx)
}

func (t *tab) Picture(ctx context.Context) ([]byte, error) {
	var picture []byte
	err := within(ctx, 20*time.Second, t.ctx, func(ctx context.Context) error {
		var err error
		picture, err = chromedp.Run(ctx, chromedp.FullScreenshot(70))
		return err
	})

	return picture, err
}

func eval[T any](ctx context.Context, t *tab, code string) (T, error) {
	var out T
	err := within(ctx, 45*time.Second, t.ctx, func(ctx context.Context) error {
		var err error
		out, err = chromedp.Run(ctx, chromedp.Evaluate[T](code, chromedp.EvalAwaitPromise))
		return err
	})

	return out, err
}

// start connects a chromedp context. The browser and the tab last as long as the
// context of their first call, so this can't use within.
func start(caller, tab context.Context, cancel func()) error {
	defer time.AfterFunc(20*time.Second, cancel).Stop()
	defer context.AfterFunc(caller, cancel)()

	return chromedp.Do(tab)
}

// within runs do in the tab's context, ending early when the caller's ends.
func within(caller context.Context, limit time.Duration, tab context.Context, do func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(tab, limit)
	defer cancel()
	defer context.AfterFunc(caller, cancel)()

	return do(ctx)
}
