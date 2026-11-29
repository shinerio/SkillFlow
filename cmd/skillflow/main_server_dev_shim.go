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

// devShimScript supplies the browser-side surface the current Wails frontend
// needs to boot and to keep every user-visible flow working. Business calls
// still go through backendClient to the same-origin /invoke gateway; this
// script adds the missing shell layer:
//
//   - real event delivery from GET /events (ndjson) into runtime.EventsOn
//   - clipboard read/write with a non-secure-context fallback
//   - server-side path selection for folder/dialog based flows
//   - prompt import/export through the server-only bridge methods
//
// Only operations that inherently require the user's local desktop (opening
// the server's file manager, replacing the running binary) degrade to a
// visible path notice instead of silently rejecting.
var devShimScript = []byte(`(function () {
  'use strict';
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
  function silentToken() {
    return sessionStorage.getItem(TOKEN_KEY) || '';
  }
  var noop = function () {};
  var serverPaths = {
    dataDir: __SKILLFLOW_DATA_DIR__,
    logDir: __SKILLFLOW_LOG_DIR__,
    version: __SKILLFLOW_VERSION__
  };
  var eventHandlers = {};

  function registerHandler(name, callback, maxCalls) {
    var key = String(name);
    var entry = { callback: callback, calls: 0, max: Number(maxCalls) || -1 };
    if (!eventHandlers[key]) eventHandlers[key] = [];
    eventHandlers[key].push(entry);
    var removed = false;
    return function () {
      if (removed) return;
      removed = true;
      var list = eventHandlers[key] || [];
      var pos = list.indexOf(entry);
      if (pos >= 0) list.splice(pos, 1);
    };
  }
  function removeHandler(name, entry) {
    var list = eventHandlers[String(name)] || [];
    var pos = list.indexOf(entry);
    if (pos >= 0) list.splice(pos, 1);
  }
  function dispatchEvent(evt) {
    var name = String(evt && evt.type ? evt.type : '');
    var list = eventHandlers[name];
    if (!list || !list.length) return;
    // emitRuntimeEvent in the desktop build passes JSON-marshalled payloads
    // as a single string argument; keep that exact callback shape.
    var payload = JSON.stringify(evt.payload === undefined ? null : evt.payload);
    list.slice().forEach(function (entry) {
      entry.calls += 1;
      try { entry.callback(payload); }
      catch (error) { console.error('SkillFlow event handler failed', error); }
      if (entry.max > 0 && entry.calls >= entry.max) removeHandler(name, entry);
    });
  }
  function startEventStream() {
    var token = silentToken();
    if (!token) {
      setTimeout(startEventStream, 1000);
      return;
    }
    var controller = new AbortController();
    window.addEventListener('beforeunload', function () { controller.abort(); });
    function connect() {
      fetch('/events', {
        headers: { 'X-SkillFlow-Token': token },
        signal: controller.signal
      }).then(function (response) {
        if (!response.ok || !response.body) throw new Error('event stream status ' + response.status);
        return response.body;
      }).then(function (body) {
        var reader = body.getReader();
        var decoder = new TextDecoder();
        var buffer = '';
        function pump() {
          return reader.read().then(function (result) {
            if (result.done) throw new Error('event stream closed');
            buffer += decoder.decode(result.value, { stream: true });
            var lines = buffer.split('\n');
            buffer = lines.pop() || '';
            for (var i = 0; i < lines.length; i++) {
              var line = lines[i].trim();
              if (!line) continue;
              try { dispatchEvent(JSON.parse(line)); }
              catch (error) { console.warn('SkillFlow dropped invalid event', error); }
            }
            return pump();
          });
        }
        return pump();
      }).catch(function (error) {
        if (controller.signal.aborted) return;
        console.warn('SkillFlow event stream reconnecting', error);
        setTimeout(connect, 2000);
      });
    }
    connect();
  }

  function invoke(method, params) {
    return fetch('/invoke', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-SkillFlow-Token': accessToken()
      },
      body: JSON.stringify({ method: method, params: params === undefined ? [] : params })
    }).then(function (response) {
      return response.text().then(function (raw) {
        var payload = null;
        try { payload = raw ? JSON.parse(raw) : null; }
        catch (error) { throw new Error(raw || ('backend status ' + response.status)); }
        if (!response.ok) throw new Error((payload && payload.error) || ('backend status ' + response.status));
        if (!payload || !payload.ok) throw new Error((payload && payload.error) || 'backend call failed');
        return payload.result;
      });
    });
  }
  function shellNotice(name) {
    var message = String(name) + ' needs a local desktop integration and is not available in the browser test shim';
    console.warn(message);
    return Promise.reject(new Error(message));
  }

  function fallbackCopy(text) {
    var area = document.createElement('textarea');
    area.value = String(text == null ? '' : text);
    area.setAttribute('readonly', '');
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.appendChild(area);
    area.select();
    var copied = false;
    try { copied = document.execCommand('copy'); } catch (error) { copied = false; }
    document.body.removeChild(area);
    return copied;
  }
  function writeClipboard(text) {
    var value = String(text == null ? '' : text);
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(value).then(function () { return true; }, function () {
        return Promise.resolve(fallbackCopy(value));
      });
    }
    return Promise.resolve(fallbackCopy(value));
  }
  function readClipboard() {
    if (navigator.clipboard && navigator.clipboard.readText) {
      return navigator.clipboard.readText().catch(function () { return ''; });
    }
    return Promise.resolve('');
  }
  function pathNotice(label, path) {
    var value = String(path == null ? '' : path);
    return writeClipboard(value).then(function () {
      window.alert(label + ': ' + value + '\n\nThe path is on the server and cannot be opened by the browser. It has been copied to the clipboard; use your SSH/SFTP client to browse it.');
    });
  }
  function requestServerPath(message, fallback) {
    var entered = window.prompt(message, fallback || '');
    return entered === null ? '' : String(entered).trim();
  }

  var appMethods = {
    GetBackendClientConfig: function () {
      return Promise.resolve({ baseUrl: window.location.origin, token: accessToken() });
    },
    GetAppVersion: function () { return Promise.resolve(serverPaths.version); },
    GetAppDataDir: function () { return Promise.resolve(serverPaths.dataDir); },
    GetLogDir: function () { return Promise.resolve(serverPaths.logDir); },
    OpenURL: function (url) {
      window.open(url, '_blank', 'noopener,noreferrer');
      return Promise.resolve();
    },
    OpenFolderDialog: function (current) {
      return Promise.resolve(requestServerPath(
        'Enter a directory path on the server (leave empty to cancel):',
        current || serverPaths.dataDir
      ));
    },
    OpenPath: function (path) { return pathNotice('Server path', path); },
    OpenLogDir: function () { return pathNotice('Server log directory', serverPaths.logDir); },
    OpenAppDataDir: function () { return pathNotice('Server data directory', serverPaths.dataDir); },
    OpenGitBackupDir: function () { return pathNotice('Server git backup directory', serverPaths.dataDir); },
    OpenMemoryInEditor: function (memoryType, moduleName) {
      var base = serverPaths.dataDir + '/memory';
      var path = memoryType === 'main'
        ? base + '/main.md'
        : memoryType === 'module'
          ? base + '/rules/' + String(moduleName || '') + '.md'
          : '';
      return pathNotice('Server memory file', path);
    },
    DownloadAppUpdate: function (url) {
      window.open(String(url || ''), '_blank', 'noopener,noreferrer');
      return Promise.resolve();
    },
    ApplyAppUpdate: function () {
      window.alert('Auto-update applies to the Windows desktop client only. Replace the server binary on the host and restart skillflow-server.service.');
      return Promise.resolve();
    },
    PrepareImportPrompts: function () {
      var path = requestServerPath(
        'Enter the path of a prompt JSON file on the server (leave empty to cancel):',
        serverPaths.dataDir + '/prompts'
      );
      if (!path) return Promise.resolve({ sessionId: '' });
      return invoke('PrepareImportPromptsFromPath', [path]);
    },
    ExportPromptsByNames: function (names) {
      var stamp = new Date().toISOString().slice(0, 16).replace(/[-:T]/g, '');
      var path = requestServerPath(
        'Enter the destination path on the server (leave empty to cancel):',
        serverPaths.dataDir + '/prompts/skillflow-prompts-' + stamp + '.json'
      );
      if (!path) return Promise.resolve('');
      return invoke('ExportPromptsToPath', [names || [], path]);
    }
  };

  window.runtime = new Proxy({
    EventsOn: function (name, callback) { return registerHandler(name, callback, -1); },
    EventsOnMultiple: function (name, callback, maxCalls) { return registerHandler(name, callback, maxCalls); },
    EventsOnce: function (name, callback) { return registerHandler(name, callback, 1); },
    EventsOff: function (name) {
      var key = String(name);
      if (!name) eventHandlers = {};
      else delete eventHandlers[key];
    },
    EventsOffAll: function () { eventHandlers = {}; },
    ClipboardGetText: readClipboard,
    ClipboardSetText: writeClipboard,
    BrowserOpenURL: function (url) { window.open(String(url || ''), '_blank', 'noopener,noreferrer'); }
  }, { get: function (target, prop) {
    return prop in target ? target[prop] : noop;
  }});
  window.go = { main: { App: new Proxy(appMethods, { get: function (target, name) {
    return name in target ? target[name] : function () { return shellNotice(name); };
  }})}};
  window.__skillflowDevShim = true;

  startEventStream();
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
