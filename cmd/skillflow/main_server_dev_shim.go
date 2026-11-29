//go:build server

package main

import (
	"bytes"
	"io/fs"
	"os"
	"strings"
	"testing/fstest"
)

// SKILLFLOW_WEB_DEV_SHIM=1 enables a temporary browser compatibility shim for
// PR1 test deployments. The shipped frontend still expects the Wails runtime
// (window.runtime / window.go), which does not exist in a plain browser and
// otherwise unmounts the whole React tree on startup.
//
// The shim is deliberately opt-in and must be removed once the real browser
// shell adaptation (lib/shell.ts, PR5) lands. It never changes the desktop
// build or a default server deployment.
const (
	devShimEnv        = "SKILLFLOW_WEB_DEV_SHIM"
	devShimScriptName = "__skillflow_dev_shim.js"
	devShimTag        = `<script src="/__skillflow_dev_shim.js"></script>`
)

// devShimScript supplies the minimum browser-side surface the current Wails
// frontend needs to boot. Business calls still go through backendClient to the
// same-origin /invoke gateway; the access token is supplied once via ?token=
// or an input prompt and kept in sessionStorage. Shell-only methods reject
// with a clear message instead of crashing the page.
var devShimScript = []byte(`(function () {
  var TOKEN_KEY = 'skillflow.web.token';
  var supplied = new URLSearchParams(window.location.search).get('token');
  if (supplied) {
    sessionStorage.setItem(TOKEN_KEY, supplied);
    history.replaceState(null, '', window.location.pathname + window.location.hash);
  }
  function accessToken() {
    var saved = sessionStorage.getItem(TOKEN_KEY);
    if (saved) return saved;
    var entered = window.prompt('SkillFlow access token (server.token on the host)') || '';
    sessionStorage.setItem(TOKEN_KEY, entered);
    return entered;
  }
  var noop = function () {};
  window.runtime = new Proxy({}, { get: function (_target, prop) {
    if (prop === 'EventsOn' || prop === 'EventsOnMultiple' || prop === 'EventsOnce') {
      return function () { return noop; };
    }
    if (prop === 'ClipboardGetText' || prop === 'ClipboardGetTextSync') {
      return function () { return Promise.resolve(''); };
    }
    return noop;
  }});
  window.go = { main: { App: new Proxy({}, { get: function (_target, name) {
    if (name === 'GetBackendClientConfig') {
      return function () {
        return Promise.resolve({ baseUrl: window.location.origin, token: accessToken() });
      };
    }
    return function () {
      return Promise.reject(new Error('Shell-only method ' + String(name) + ' is unavailable in the browser test shim'));
    };
  }})}};
  window.__skillflowDevShim = true;
})();
`)

// devShimFrontendFS returns a read-only in-memory copy of the embedded
// frontend with the shim injected into index.html. fstest.MapFS is used as a
// minimal stdlib-only overlay that satisfies http.FileServerFS; the desktop
// build never sees this code.
func devShimFrontendFS(base fs.FS, enabled bool) (fs.FS, error) {
	if !enabled {
		return base, nil
	}
	out := fstest.MapFS{}
	err := fs.WalkDir(base, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		data, err := fs.ReadFile(base, name)
		if err != nil {
			return err
		}
		if name == "index.html" {
			data, err = patchDevShimIndex(data)
			if err != nil {
				return err
			}
		}
		out[name] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out[devShimScriptName] = &fstest.MapFile{Data: devShimScript}
	return out, nil
}

func patchDevShimIndex(data []byte) ([]byte, error) {
	if bytes.Contains(data, []byte(devShimTag)) {
		return data, nil
	}
	index := bytes.LastIndex(data, []byte("</head>"))
	if index < 0 {
		// Module scripts are deferred, so a classic script appended at the
		// end still runs before them.
		return append(data, []byte(devShimTag)...), nil
	}
	patched := make([]byte, 0, len(data)+len(devShimTag))
	patched = append(patched, data[:index]...)
	patched = append(patched, []byte(devShimTag)...)
	patched = append(patched, data[index:]...)
	return patched, nil
}

// devShimEnabled reports whether the temporary browser shim was requested.
func devShimEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(devShimEnv)), "1")
}
