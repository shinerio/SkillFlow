//go:build server

package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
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

	devShimDataDirPlaceholder = `__SKILLFLOW_DATA_DIR__`
	devShimLogDirPlaceholder  = `__SKILLFLOW_LOG_DIR__`
	devShimVersionPlaceholder = `__SKILLFLOW_VERSION__`
)

// devShimScript supplies the minimum browser-side surface the current Wails
// frontend needs to boot. Business calls still go through backendClient to the
// same-origin /invoke gateway; the access token is supplied once via ?token=
// or an input prompt and kept in sessionStorage.
//
// Shell-only methods are given a browser equivalent where one exists. The
// server-side paths and version are injected by devShimFrontendFS. Methods
// that genuinely require a local OS integration reject with a visible hint.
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
  var serverPaths = {
    dataDir: __SKILLFLOW_DATA_DIR__,
    logDir: __SKILLFLOW_LOG_DIR__,
    version: __SKILLFLOW_VERSION__
  };
  function shellNotice(name) {
    var message = String(name) + ' needs a local desktop integration and is not available in the browser test shim';
    console.warn(message);
    return Promise.reject(new Error(message));
  }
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
    if (name === 'GetAppVersion') {
      return function () { return Promise.resolve(serverPaths.version); };
    }
    if (name === 'GetAppDataDir') {
      return function () { return Promise.resolve(serverPaths.dataDir); };
    }
    if (name === 'GetLogDir') {
      return function () { return Promise.resolve(serverPaths.logDir); };
    }
    if (name === 'OpenURL') {
      return function (url) {
        window.open(url, '_blank', 'noopener,noreferrer');
        return Promise.resolve();
      };
    }
    if (name === 'OpenFolderDialog') {
      return function (current) {
        window.alert('Web test shim: browsing the server file system is not available yet.\nEnter the server-side path directly (current: ' + (current || 'none') + ').');
        return Promise.resolve('');
      };
    }
    if (name === 'OpenLogDir' || name === 'OpenAppDataDir') {
      return function () {
        var path = name === 'OpenLogDir' ? serverPaths.logDir : serverPaths.dataDir;
        window.alert('Server path: ' + path);
        return Promise.resolve();
      };
    }
    return function () { return shellNotice(name); };
  }})}};
  window.__skillflowDevShim = true;
})();
`)

// devShimFrontendFS returns a read-only in-memory copy of the embedded
// frontend with the shim injected into index.html. fstest.MapFS is used as a
// minimal stdlib-only overlay that satisfies http.FileServerFS; the desktop
// build never sees this code.
func devShimFrontendFS(base fs.FS, enabled bool, dataDir string) (fs.FS, error) {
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
	out[devShimScriptName] = &fstest.MapFile{Data: devShimScriptFor(dataDir)}
	return out, nil
}

// devShimScriptFor injects server-side facts into the browser shim as JSON
// string literals, so paths containing quotes or backslashes stay safe.
func devShimScriptFor(dataDir string) []byte {
	script := devShimScript
	script = bytes.ReplaceAll(script, []byte(devShimDataDirPlaceholder), jsonString(filepath.ToSlash(dataDir)))
	script = bytes.ReplaceAll(script, []byte(devShimLogDirPlaceholder), jsonString(filepath.ToSlash(filepath.Join(dataDir, "logs"))))
	script = bytes.ReplaceAll(script, []byte(devShimVersionPlaceholder), jsonString(Version))
	return script
}

func jsonString(value string) []byte {
	encoded, err := json.Marshal(value)
	if err != nil {
		return []byte(`""`)
	}
	return encoded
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
