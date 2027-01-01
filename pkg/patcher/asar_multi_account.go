package patcher

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	multiAccountMainStart    = "/* __ANTIGRAVITY_CLEANER_MULTI_ACCOUNT_MAIN_V1__ */"
	multiAccountMainEnd      = "/* __END_ANTIGRAVITY_CLEANER_MULTI_ACCOUNT_MAIN__ */"
	multiAccountPreloadStart = "/* __ANTIGRAVITY_CLEANER_MULTI_ACCOUNT_PRELOAD_V1__ */"
	multiAccountPreloadEnd   = "/* __END_ANTIGRAVITY_CLEANER_MULTI_ACCOUNT_PRELOAD__ */"
	remarkGfmPreloadStart    = "/* __ANTIGRAVITY_CLEANER_REMARK_GFM_V1__ */"
	remarkGfmPreloadEnd      = "/* __END_ANTIGRAVITY_CLEANER_REMARK_GFM__ */"
)

// MultiAccountUIOptions controls optional in-app UI components injected into app.asar.
type MultiAccountUIOptions struct {
	DisableAll            bool // AG_CLEANER_NO_UI=1
	DisablePanel          bool // AG_CLEANER_NO_PANEL=1
	DisableAccountPopover bool // AG_CLEANER_NO_ACCOUNT_POPOVER=1
}

func envBoolTrue(name string) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(name)))
	return v == "1" || v == "true" || v == "yes"
}

// MultiAccountUIOptionsFromEnv reads UI opt-out flags from environment variables.
func MultiAccountUIOptionsFromEnv() MultiAccountUIOptions {
	return MultiAccountUIOptions{
		DisableAll:            envBoolTrue("AG_CLEANER_NO_UI"),
		DisablePanel:          envBoolTrue("AG_CLEANER_NO_PANEL"),
		DisableAccountPopover: envBoolTrue("AG_CLEANER_NO_ACCOUNT_POPOVER"),
	}
}

func buildRemarkGfmPreloadScript() string {
	return "\n;\n" + remarkGfmPreloadStart + "\n" + `(function () {
  try {
    const { webFrame } = require('electron');
    if (webFrame && typeof webFrame.executeJavaScript === 'function') {
      const g = typeof globalThis !== 'undefined' ? globalThis : (typeof window !== 'undefined' ? window : null);
      const h = g && g.location && g.location.hostname;
      const okHost = !g || !g.location || (/^https?:$/.test(g.location.protocol || '') && (h === '127.0.0.1' || h === 'localhost' || h === '[::1]' || h === '::1'));
      if (okHost && !(g && g.top && g.self && g.top !== g.self)) {
        const remarkHook = "(function(){try{var g=typeof globalThis!=='undefined'?globalThis:(typeof window!=='undefined'?window:null);if(!g||g.__AGY_REMARK_GFM_NO_SINGLE_TILDE__)return;g.__AGY_REMARK_GFM_NO_SINGLE_TILDE__=true;function wrap(m){if(!m||(typeof m!=='object'&&typeof m!=='function'))return m;var orig=m.default;if(typeof orig!=='function'||orig.__agyNoSingleTilde)return m;var fn=function(opts){var merged=opts&&typeof opts==='object'?Object.assign({},opts,{singleTilde:opts.singleTilde===true}):{singleTilde:false};return orig.call(this,merged);};fn.__agyNoSingleTilde=true;var out={};var keys=Object.getOwnPropertyNames(m);for(var i=0;i<keys.length;i++){if(keys[i]==='default')continue;var d=Object.getOwnPropertyDescriptor(m,keys[i]);if(d)Object.defineProperty(out,keys[i],d);}Object.defineProperty(out,'default',{value:fn,enumerable:true,configurable:true,writable:true});return out;}var cur=g['remark-gfm'];var wrapped=cur!==undefined?wrap(cur):undefined;Object.defineProperty(g,'remark-gfm',{configurable:true,enumerable:true,get:function(){return wrapped;},set:function(v){wrapped=wrap(v);}});}catch(e){}})();";
        void Promise.resolve(webFrame.executeJavaScript(remarkHook)).catch(function () {});
      }
    }
  } catch (_) {}
})();
` + "\n" + remarkGfmPreloadEnd + "\n"
}

func buildMultiAccountMainScript(cleanerExecPath string) string {
	escapedCleaner := strings.ReplaceAll(cleanerExecPath, `\`, `\\`)
	escapedCleaner = strings.ReplaceAll(escapedCleaner, `'`, `\'`)

	return "\n;\n" + multiAccountMainStart + "\n" + `(function () {
  try {
    const electron = require('electron');
    const fs = require('fs');
    const path = require('path');
    const os = require('os');
    const { execFile, spawn } = require('child_process');
    const { app, ipcMain } = electron;
    if (!ipcMain || !app) return;

    const EMBEDDED_CLEANER_PATH = '` + escapedCleaner + `';
    const EMAIL_RE = /[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}/;

    function getAccountsDir() {
      return path.join(os.homedir(), '.config', 'antigravity-cleaner', 'accounts');
    }

    function getConfigPath() {
      if (process.env.AGC_CONFIG_PATH && process.env.AGC_CONFIG_PATH.trim()) {
        return process.env.AGC_CONFIG_PATH.trim();
      }
      return path.join(os.homedir(), '.config', 'antigravity-cleaner', 'config.json');
    }

    function readSmartProxyEnabled() {
      try {
        const envVal = String(process.env.AGC_SMART_PROXY || '').trim().toLowerCase();
        if (envVal === '0' || envVal === 'false' || envVal === 'no' || envVal === 'off') return false;
        if (envVal === '1' || envVal === 'true' || envVal === 'yes' || envVal === 'on') return true;
        const cfgPath = getConfigPath();
        if (fs.existsSync(cfgPath)) {
          const parsed = JSON.parse(fs.readFileSync(cfgPath, 'utf8'));
          if (parsed && typeof parsed.smart_proxy_enabled === 'boolean') {
            return parsed.smart_proxy_enabled;
          }
        }
      } catch (_) {}
      return true;
    }

    function writeSmartProxyEnabled(enabled) {
      const cfgPath = getConfigPath();
      const dir = path.dirname(cfgPath);
      fs.mkdirSync(dir, { recursive: true });
      let cfg = {};
      try {
        if (fs.existsSync(cfgPath)) {
          const parsed = JSON.parse(fs.readFileSync(cfgPath, 'utf8'));
          if (parsed && typeof parsed === 'object') cfg = parsed;
        }
      } catch (_) {}
      cfg.smart_proxy_enabled = Boolean(enabled);
      fs.writeFileSync(cfgPath, JSON.stringify(cfg, null, 2) + '\n', 'utf8');
    }

    function getHubDir() {
      if (process.platform === 'win32') {
        return path.join(process.env.APPDATA || path.join(os.homedir(), 'AppData', 'Roaming'), 'Antigravity');
      }
      if (process.platform === 'darwin') {
        return path.join(os.homedir(), 'Library', 'Application Support', 'Antigravity');
      }
      return path.join(os.homedir(), '.config', 'Antigravity');
    }

    function detectActiveEmail() {
      try {
        const storagePath = path.join(getHubDir(), 'app_storage.json');
        if (fs.existsSync(storagePath)) {
          const raw = fs.readFileSync(storagePath, 'utf8');
          try {
            const parsed = JSON.parse(raw);
            if (parsed) {
              if (typeof parsed['agy.onboarding.lastLoginUsername'] === 'string' && parsed['agy.onboarding.lastLoginUsername']) {
                return parsed['agy.onboarding.lastLoginUsername'];
              }
              if (typeof parsed['jetski.onboarding.lastLoginUsername'] === 'string' && parsed['jetski.onboarding.lastLoginUsername']) {
                return parsed['jetski.onboarding.lastLoginUsername'];
              }
            }
          } catch (_) {}
          const m = raw.match(EMAIL_RE);
          if (m) return m[0];
        }
      } catch (_) {}
      return '';
    }

    function resolveCleanerBinary() {
      const candidates = [];
      if (EMBEDDED_CLEANER_PATH) candidates.push(EMBEDDED_CLEANER_PATH);
      const binName = process.platform === 'win32' ? 'antigravity-cleaner.exe' : 'antigravity-cleaner';
      candidates.push(
        path.join(os.homedir(), '.local', 'bin', binName),
        '/usr/local/bin/' + binName,
        '/usr/bin/' + binName,
        path.join(os.homedir(), 'bin', binName)
      );
      if (process.platform === 'win32' && process.env.LOCALAPPDATA) {
        candidates.push(path.join(process.env.LOCALAPPDATA, 'antigravity-cleaner', binName));
      }
      for (const c of candidates) {
        try {
          if (c && fs.existsSync(c) && fs.statSync(c).isFile()) return c;
        } catch (_) {}
      }
      return binName;
    }

    function isValidName(name) {
      return typeof name === 'string' && name.length > 0 && name !== '.' && name !== '..' && !/[\/\\]/.test(name) && !name.includes('..');
    }

    function listSavedAccounts() {
      const dir = getAccountsDir();
      const list = [];
      const seen = new Set();
      if (!fs.existsSync(dir)) return list;
      const entries = fs.readdirSync(dir, { withFileTypes: true });
      for (const e of entries) {
        let name = '';
        let raw = '';
        try {
          if (e.isDirectory()) {
            name = e.name;
            const p = path.join(dir, name, 'profile.json');
            if (fs.existsSync(p)) raw = fs.readFileSync(p, 'utf8');
          } else if (e.isFile() && e.name.endsWith('.json')) {
            name = e.name.slice(0, -5);
            raw = fs.readFileSync(path.join(dir, e.name), 'utf8');
          }
          if (raw && !seen.has(name)) {
            seen.add(name);
            const acc = JSON.parse(raw);
            list.push({
              name: acc.name || name,
              email: acc.email || '',
              saved_at: acc.saved_at || '',
              source: acc.source === 'hub' ? 'Standalone' : 'IDE',
            });
          }
        } catch (_) {}
      }
      list.sort((a, b) => a.name.localeCompare(b.name));
      return list;
    }

    ipcMain.handle('cleaner:list-accounts', async () => {
      return {
        accounts: listSavedAccounts(),
        activeEmail: detectActiveEmail(),
      };
    });

    ipcMain.handle('cleaner:save-account', async (_evt, name) => {
      if (!isValidName(name)) {
        return { ok: false, error: 'Invalid account name' };
      }
      const cleanerBin = resolveCleanerBinary();
      return new Promise((resolve) => {
        execFile(cleanerBin, ['account', 'save', name], { timeout: 15000 }, (err, stdout, stderr) => {
          if (err) {
            resolve({ ok: false, error: (stderr || stdout || err.message || 'Save failed').trim() });
          } else {
            resolve({ ok: true });
          }
        });
      });
    });

    ipcMain.handle('cleaner:delete-account', async (_evt, name) => {
      if (!isValidName(name)) {
        return { ok: false, error: 'Invalid account name' };
      }
      const dir = getAccountsDir();
      try {
        const flat = path.join(dir, name + '.json');
        const sub = path.join(dir, name);
        if (fs.existsSync(flat)) fs.unlinkSync(flat);
        if (fs.existsSync(sub)) fs.rmSync(sub, { recursive: true, force: true });
        return { ok: true };
      } catch (err) {
        return { ok: false, error: err.message || 'Delete failed' };
      }
    });

    function spawnDetachedCleanerAndRelaunch(cleanerArgs, logLabel) {
      const cleanerBin = resolveCleanerBinary();
      const parentPid = process.pid;
      const execPath = process.execPath;
      const relaunchArgs = process.argv.slice(1).filter((a) => !a.startsWith('--inspect'));

      const helperScript = [
        "const { execFileSync, spawn } = require('child_process');",
        "const fs = require('fs');",
        "const path = require('path');",
        "const os = require('os');",
        "const parentPid = Number(process.argv[1]);",
        "const cleanerBin = process.argv[2];",
        "const cleanerArgs = JSON.parse(process.argv[3] || '[]');",
        "const execPath = process.argv[4];",
        "const relaunchArgs = JSON.parse(process.argv[5] || '[]');",
        "const logLabel = process.argv[6] || 'action';",
        "const logFile = path.join(os.homedir(), '.config', 'antigravity-cleaner', 'switch.log');",
        "function log(msg) { try { fs.appendFileSync(logFile, new Date().toISOString() + ' ' + msg + '\\n'); } catch (_) {} }",
        "function isAlive(pid) { try { process.kill(pid, 0); return true; } catch (_) { return false; } }",
        "function killOrphans() {",
        "  try {",
        "    if (process.platform === 'win32') {",
        "      try { execFileSync('taskkill', ['/F', '/IM', 'language_server.exe'], { stdio: 'ignore' }); } catch (_) {}",
        "      try { execFileSync('taskkill', ['/F', '/IM', 'language_server_windows_x64.exe'], { stdio: 'ignore' }); } catch (_) {}",
        "      try { execFileSync('taskkill', ['/F', '/FI', 'PID ne ' + process.pid, '/IM', path.basename(execPath)], { stdio: 'ignore' }); } catch (_) {}",
        "    } else {",
        "      const selfPid = String(process.pid);",
        "      const selfPpid = String(process.ppid || 0);",
        "      const patterns = ['language_server', 'sidecar_sdk/register_loader.js', execPath];",
        "      for (const pat of patterns) {",
        "        try {",
        "          const out = execFileSync('pgrep', ['-f', pat], { encoding: 'utf8' });",
        "          for (const line of out.split(/\\r?\\n/)) {",
        "            const p = line.trim();",
        "            if (p && p !== selfPid && p !== selfPpid) {",
        "              try { process.kill(Number(p), 'SIGKILL'); } catch (_) {}",
        "            }",
        "          }",
        "        } catch (_) {}",
        "      }",
        "    }",
        "  } catch (_) {}",
        "}",
        "let tries = 0;",
        "const timer = setInterval(() => {",
        "  tries++;",
        "  if (!isAlive(parentPid) || tries > 100) {",
        "    clearInterval(timer);",
        "    killOrphans();",
        "    setTimeout(() => {",
        "      killOrphans();",
        "      try {",
        "        const out = execFileSync(cleanerBin, cleanerArgs, { encoding: 'utf8', timeout: 20000 });",
        "        log(logLabel + ' ok -> ' + (out || '').trim());",
        "      } catch (err) {",
        "        log(logLabel + ' err: ' + (err && (err.stderr || err.message || err)));",
        "      }",
        "      try {",
        "        const lockDir = process.platform === 'win32'",
        "          ? path.join(process.env.APPDATA || path.join(os.homedir(), 'AppData', 'Roaming'), 'Antigravity')",
        "          : (process.platform === 'darwin'",
        "            ? path.join(os.homedir(), 'Library', 'Application Support', 'Antigravity')",
        "            : path.join(os.homedir(), '.config', 'Antigravity'));",
        "        for (const lf of ['SingletonLock', 'SingletonSocket', 'SingletonCookie']) {",
        "          try { fs.unlinkSync(path.join(lockDir, lf)); } catch (_) {}",
        "        }",
        "      } catch (_) {}",
        "      const env = Object.assign({}, process.env);",,
        "      delete env.ELECTRON_RUN_AS_NODE;",
        "      try {",
        "        const child = spawn(execPath, relaunchArgs, { detached: true, stdio: 'ignore', env });",
        "        child.unref();",
        "      } catch (err) {",
        "        log('relaunch err: ' + (err && err.message));",
        "      }",
        "      process.exit(0);",
        "    }, 500);",
        "  }",
        "}, 150);"
      ].join('\n');

      const childEnv = Object.assign({}, process.env, { ELECTRON_RUN_AS_NODE: '1' });
      const helper = spawn(
        execPath,
        ['-e', helperScript, String(parentPid), cleanerBin, JSON.stringify(cleanerArgs), execPath, JSON.stringify(relaunchArgs), logLabel],
        { detached: true, stdio: 'ignore', env: childEnv }
      );
      helper.unref();

      setTimeout(() => {
        app.exit(0);
      }, 150);

      return { ok: true };
    }

    ipcMain.handle('cleaner:switch-account', async (_evt, name) => {
      if (!isValidName(name)) {
        return { ok: false, error: 'Invalid account name' };
      }
      return spawnDetachedCleanerAndRelaunch(['account', 'switch', name, '--force'], 'switch:' + name);
    });

    ipcMain.handle('cleaner:add-account', async () => {
      return spawnDetachedCleanerAndRelaunch(['account', 'logout', '--force'], 'add-account');
    });

    function formatVpnName(raw) {
      const s = String(raw || '').trim();
      if (!s) return 'VPN';
      const cleaned = s.replace(/\d+$/, '').replace(/[-_]+/g, ' ').trim();
      if (!cleaned) return s;
      const lower = cleaned.toLowerCase();
      if (lower === 'wg') return 'WireGuard';
      if (lower === 'tun' || lower === 'utun' || lower === 'ppp') return 'TUN';
      return cleaned.replace(/\b[a-z]/g, (ch) => ch.toUpperCase());
    }

    function probeTcpOpen(host, port, timeoutMs) {
      const net = require('net');
      return new Promise((resolve) => {
        const sock = net.createConnection({ host, port });
        let settled = false;
        const done = (ok) => {
          if (settled) return;
          settled = true;
          try { sock.destroy(); } catch (_) {}
          resolve(ok);
        };
        sock.setTimeout(timeoutMs || 350);
        sock.once('connect', () => done(true));
        sock.once('timeout', () => done(false));
        sock.once('error', () => done(false));
      });
    }

    function detectPortOwnerName(port) {
      try {
        const { execFileSync } = require('child_process');
        if (process.platform === 'linux') {
          try {
            const out = execFileSync('ss', ['-ltnp', 'sport = :' + port], { encoding: 'utf8', timeout: 800, stdio: ['ignore', 'pipe', 'ignore'] });
            const m = out.match(/users:\(\("([^"]+)"/);
            if (m && m[1]) return m[1];
          } catch (_) {}
        } else if (process.platform === 'darwin') {
          try {
            const out = execFileSync('lsof', ['-nP', '-iTCP:' + port, '-sTCP:LISTEN', '-F', 'c'], { encoding: 'utf8', timeout: 800, stdio: ['ignore', 'pipe', 'ignore'] });
            const line = out.split('\n').find((l) => l.startsWith('c'));
            if (line && line.length > 1) return line.slice(1).trim();
          } catch (_) {}
        } else if (process.platform === 'win32') {
          try {
            const ps = "$c=Get-NetTCPConnection -State Listen -LocalPort " + port + " -ErrorAction SilentlyContinue | Select-Object -First 1; if($c){(Get-Process -Id $c.OwningProcess -ErrorAction SilentlyContinue).ProcessName}";
            const out = execFileSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', ps], { encoding: 'utf8', timeout: 1500, stdio: ['ignore', 'pipe', 'ignore'] }).trim();
            if (out) return out;
          } catch (_) {}
        }
      } catch (_) {}
      return '';
    }

    function detectActiveTunLabel() {
      try {
        const { execFileSync } = require('child_process');
        if (process.platform === 'linux') {
          // Priority 1: Check actual default route interface first (accurate even with split-tunnel VPNs)
          try {
            const routeOut = execFileSync('ip', ['-o', 'route', 'get', '1.1.1.1'], { encoding: 'utf8', timeout: 800, stdio: ['ignore', 'pipe', 'ignore'] });
            const m = routeOut.match(/\bdev\s+(\S+)/);
            if (m && m[1] && m[1] !== 'lo') {
              const iface = m[1];
              const isVirtual = !fs.existsSync('/sys/class/net/' + iface + '/device');
              const isTun = fs.existsSync('/sys/class/net/' + iface + '/tun_flags');
              if (isVirtual || isTun) return formatVpnName(iface);
            }
          } catch (_) {}
          // Fallback: any non-down tun_flags device
          if (fs.existsSync('/sys/class/net')) {
            const ifaces = fs.readdirSync('/sys/class/net');
            for (const iface of ifaces) {
              if (iface === 'lo') continue;
              if (fs.existsSync('/sys/class/net/' + iface + '/tun_flags')) {
                let state = '';
                try { state = fs.readFileSync('/sys/class/net/' + iface + '/operstate', 'utf8').trim(); } catch (_) {}
                if (state !== 'down') return formatVpnName(iface);
              }
            }
          }
        } else if (process.platform === 'darwin') {
          try {
            const out = execFileSync('route', ['-n', 'get', 'default'], { encoding: 'utf8', timeout: 800, stdio: ['ignore', 'pipe', 'ignore'] });
            const m = out.match(/interface:\s*(\S+)/i);
            if (m && m[1] && /^(utun|tun|wg|ppp)/i.test(m[1])) return formatVpnName(m[1]);
          } catch (_) {}
        } else if (process.platform === 'win32') {
          try {
            const ps = "$r=Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue | Sort-Object RouteMetric,InterfaceMetric | Select-Object -First 1; if($r){$a=Get-NetAdapter -InterfaceIndex $r.InterfaceIndex -ErrorAction SilentlyContinue; if($a -and $a.Status -eq 'Up' -and ($a.Virtual -eq $true -or $a.HardwareInterface -eq $false)){$a.InterfaceDescription}}";
            const out = execFileSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', ps], { encoding: 'utf8', timeout: 1800, stdio: ['ignore', 'pipe', 'ignore'] }).trim();
            if (out) return out;
          } catch (_) {}
        }
      } catch (_) {}
      return '';
    }

    async function parseProxyTarget() {
      if (!readSmartProxyEnabled()) {
        return { direct: true, proxyHost: 'generativelanguage.googleapis.com', proxyPort: 443, label: 'Disabled (Direct)', smartProxyEnabled: false };
      }

      // 1. Live OS-level TUN/VPN detection (works instantly when switching VPN clients, no restart needed)
      const tunLabel = detectActiveTunLabel();
      if (tunLabel) {
        return { direct: true, proxyHost: 'generativelanguage.googleapis.com', proxyPort: 443, label: tunLabel };
      }

      // 2. Live scan of launch-time proxy arg (only if still alive) + common local proxy ports
      const candidates = [];
      const seen = new Set();
      const pushCand = (host, port) => {
        const key = host + ':' + port;
        if (!port || seen.has(key)) return;
        seen.add(key);
        candidates.push({ host, port });
      };
      try {
        const proxyArg = process.argv.find((a) => a.startsWith('--proxy-server='));
        const rawProxy = proxyArg ? proxyArg.split('=')[1] : (process.env.HTTPS_PROXY || process.env.ALL_PROXY || '');
        const m = rawProxy.match(/([0-9a-zA-Z.-]+):(\d+)/);
        if (m) pushCand(m[1], Number(m[2]));
      } catch (_) {}
      for (const p of [20808, 10808, 7890, 2080, 10809, 2081, 1080]) pushCand('127.0.0.1', p);

      for (const c of candidates) {
        if (await probeTcpOpen(c.host, c.port, 300)) {
          const owner = detectPortOwnerName(c.port);
          const addr = c.host + ':' + c.port;
          return {
            direct: false,
            proxyHost: c.host,
            proxyPort: c.port,
            label: owner ? (owner + ' :' + c.port) : addr,
          };
        }
      }

      // 3. Fallback: direct reachability probe
      return { direct: true, proxyHost: 'generativelanguage.googleapis.com', proxyPort: 443, label: 'Direct' };
    }

    function probeProxyPing(target) {
      const net = require('net');
      const tls = require('tls');
      const started = Date.now();
      return new Promise((resolve) => {
        if (target.direct) {
          let settled = false;
          let tlsSock = null;
          const done = (ok, tunnelOk) => {
            if (settled) return;
            settled = true;
            const ms = Date.now() - started;
            try { if (tlsSock) tlsSock.destroy(); } catch (_) {}
            resolve({ ok, tunnelOk, ms });
          };
          try {
            tlsSock = tls.connect({ host: 'generativelanguage.googleapis.com', port: 443, servername: 'generativelanguage.googleapis.com', rejectUnauthorized: false });
            tlsSock.setTimeout(4000);
            tlsSock.once('secureConnect', () => {
              try {
                tlsSock.write('HEAD / HTTP/1.1\r\nHost: generativelanguage.googleapis.com\r\nConnection: close\r\n\r\n');
              } catch (_) { done(true, false); }
            });
            tlsSock.once('data', () => done(true, true));
            tlsSock.on('timeout', () => done(false, false));
            tlsSock.on('error', () => done(false, false));
          } catch (_) { done(false, false); }
          return;
        }
        const sock = net.createConnection({ host: target.proxyHost, port: target.proxyPort });
        let settled = false;
        let tlsSock = null;
        const done = (ok, tunnelOk) => {
          if (settled) return;
          settled = true;
          const ms = Date.now() - started;
          try { if (tlsSock) tlsSock.destroy(); } catch (_) {}
          try { sock.destroy(); } catch (_) {}
          resolve({ ok, tunnelOk, ms });
        };
        sock.setTimeout(4000);
        sock.on('connect', () => {
          try {
            sock.write('CONNECT generativelanguage.googleapis.com:443 HTTP/1.1\r\nHost: generativelanguage.googleapis.com:443\r\n\r\n');
          } catch (_) {
            done(true, false);
          }
        });
        sock.once('data', (chunk) => {
          const head = chunk.toString('utf8');
          if (!/^HTTP\/1\.[01]\s+200\b/i.test(head)) {
            done(true, false);
            return;
          }
          try {
            tlsSock = tls.connect({
              socket: sock,
              servername: 'generativelanguage.googleapis.com',
              rejectUnauthorized: false,
            });
            tlsSock.setTimeout(4000);
            tlsSock.once('secureConnect', () => {
              try {
                tlsSock.write('HEAD / HTTP/1.1\r\nHost: generativelanguage.googleapis.com\r\nConnection: close\r\n\r\n');
              } catch (_) {
                done(true, false);
              }
            });
            tlsSock.once('data', () => done(true, true));
            tlsSock.on('timeout', () => done(true, false));
            tlsSock.on('error', () => done(true, false));
          } catch (_) {
            done(true, false);
          }
        });
        sock.on('timeout', () => done(false, false));
        sock.on('error', () => done(false, false));
      });
    }

    ipcMain.handle('cleaner:ping-proxy', async () => {
      const smartProxyEnabled = readSmartProxyEnabled();
      const target = await parseProxyTarget();
      const res = await probeProxyPing(target);
      return {
        smartProxyEnabled,
        proxyLabel: target.label,
        proxyOk: res.ok,
        tunnelOk: res.tunnelOk,
        pingMs: res.ms,
      };
    });

    ipcMain.handle('cleaner:toggle-smart-proxy', async (_evt, enabled) => {
      const next = typeof enabled === 'boolean' ? enabled : !readSmartProxyEnabled();
      try {
        writeSmartProxyEnabled(next);
      } catch (err) {
        return { ok: false, error: (err && err.message) || 'Failed to save config' };
      }
      const cleanerBin = resolveCleanerBinary();
      await new Promise((resolve) => {
        execFile(cleanerBin, ['smart-proxy', next ? 'on' : 'off'], { timeout: 15000 }, () => resolve());
      });
      return {
        ok: true,
        smartProxyEnabled: next,
        msg: next
          ? 'Smart Proxy enabled. Restart Antigravity to apply.'
          : 'Smart Proxy disabled (Direct/DNS mode). Restart Antigravity to apply.',
      };
    });

    ipcMain.handle('cleaner:get-status', async () => {
      const accounts = listSavedAccounts();
      const activeEmail = detectActiveEmail();

      let corePatched = false;
      let enterpriseActive = false;
      let antiUpdate = false;
      try {
        const resDir = process.resourcesPath || path.join(path.dirname(process.execPath), 'resources');
        const binDir = path.join(resDir, 'bin');
        if (fs.existsSync(binDir)) {
          const entries = fs.readdirSync(binDir);
          const hasBak = entries.some((f) => f.startsWith('language_server') && f.endsWith('.agybak'));
          const hasBin = entries.some((f) => f.startsWith('language_server') && (f.endsWith('.bin') || f.endsWith('.bin.exe')));
          corePatched = hasBak || hasBin;
          if (process.platform === 'win32' || process.platform === 'darwin') {
            enterpriseActive = corePatched;
          } else {
            enterpriseActive = hasBin;
          }
        }
        const ymlPath = path.join(resDir, 'app-update.yml');
        if (fs.existsSync(ymlPath)) {
          antiUpdate = fs.readFileSync(ymlPath, 'utf8').includes('127.0.0.1:0');
        }
      } catch (_) {}

      const smartProxyEnabled = readSmartProxyEnabled();
      const target = await parseProxyTarget();
      const ping = await probeProxyPing(target);

      return {
        corePatched,
        enterpriseActive,
        antiUpdate,
        smartProxyEnabled,
        proxyLabel: target.label,
        proxyOk: ping.ok,
        tunnelOk: ping.tunnelOk,
        pingMs: ping.ms,
        activeEmail,
        savedCount: accounts.length,
      };
    });

    ipcMain.handle('cleaner:run-action', async (_evt, action) => {
      const cleanerBin = resolveCleanerBinary();
      if (action === 'gui') {
        try {
          const child = spawn(cleanerBin, ['gui'], { detached: true, stdio: 'ignore' });
          child.unref();
          return { ok: true, msg: 'Cleaner GUI opened in browser.' };
        } catch (err) {
          return { ok: false, error: err.message || 'Failed to launch GUI' };
        }
      }
      if (action === 'clean') {
        return new Promise((resolve) => {
          execFile(cleanerBin, ['clean'], { timeout: 15000 }, (err, stdout, stderr) => {
            if (err) {
              resolve({ ok: false, error: (stderr || stdout || err.message || 'Clean failed').trim() });
            } else {
              resolve({ ok: true, msg: 'Cache & quota tokens cleaned.' });
            }
          });
        });
      }
      if (action === 'patch') {
        return spawnDetachedCleanerAndRelaunch(['patch', 'safe'], 'patch');
      }
      return { ok: false, error: 'Unknown action' };
    });
  } catch (_) {}
})();
` + "\n" + multiAccountMainEnd + "\n"
}

func buildMultiAccountPreloadScript(opts MultiAccountUIOptions) string {
	enablePanel := "true"
	if opts.DisableAll || opts.DisablePanel {
		enablePanel = "false"
	}
	enablePopover := "true"
	if opts.DisableAll || opts.DisableAccountPopover {
		enablePopover = "false"
	}
	return "\n;\n" + multiAccountPreloadStart + "\n" + `(function () {
  try {
    const { ipcRenderer } = require('electron');
    if (!ipcRenderer || typeof window === 'undefined' || typeof document === 'undefined') return;
    const ENABLE_PANEL = ` + enablePanel + `;
    const ENABLE_ACC_POPOVER = ` + enablePopover + `;
    if (!ENABLE_PANEL && !ENABLE_ACC_POPOVER) return;

    const EMAIL_RE = /[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}/;
    const MASKED_EMAIL_RE = /[a-zA-Z0-9._%+*-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}/;
    const TRUNCATED_EMAIL_RE = /[a-zA-Z0-9._%+*-]+@[a-zA-Z0-9.-]*(?:\.{2,}|…)/;
    let cachedActiveEmail = '';
    let popoverEl = null;
    let maskEmailsEnabled = false;
    try {
      const savedMask = window.localStorage && window.localStorage.getItem('ag_cleaner_mask_emails');
      if (savedMask === '1') maskEmailsEnabled = true;
    } catch (_) {}

    function maskEmail(email) {
      if (!email || !maskEmailsEnabled) return email;
      const atIdx = email.indexOf('@');
      if (atIdx <= 0) return email;
      const local = email.slice(0, atIdx);
      const domain = email.slice(atIdx);
      if (local.length <= 2) return local[0] + '***' + domain;
      if (local.length <= 4) return local.slice(0, 2) + '***' + domain;
      return local.slice(0, 2) + '***' + local.slice(-1) + domain;
    }

    function refreshActiveEmail() {
      ipcRenderer.invoke('cleaner:list-accounts').then((res) => {
        if (res && res.activeEmail) cachedActiveEmail = res.activeEmail;
      }).catch(() => {});
    }
    refreshActiveEmail();

    function ensureStyles() {
      if (document.getElementById('ag-cleaner-acc-styles')) return;
      const style = document.createElement('style');
      style.id = 'ag-cleaner-acc-styles';
      style.textContent = [
        '#ag-cleaner-acc-popover {',
        '  position: fixed; z-index: 2147483647; width: 310px;',
        '  background: #ffffff; color: #1f2328; border: 1px solid rgba(0,0,0,0.12);',
        '  border-radius: 14px; box-shadow: 0 12px 36px rgba(0,0,0,0.18);',
        '  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;',
        '  font-size: 13px; padding: 10px; user-select: none;',
        '}',
        '@media (prefers-color-scheme: dark) {',
        '  #ag-cleaner-acc-popover { background: #1e1f22; color: #e6edf3; border-color: rgba(255,255,255,0.12); }',
        '  .ag-acc-item:hover { background: rgba(255,255,255,0.08) !important; }',
        '  .ag-acc-input { background: #2b2d31 !important; color: #e6edf3 !important; border-color: rgba(255,255,255,0.16) !important; }',
        '}',
        '.ag-acc-hdr { display:flex; align-items:center; justify-content:space-between; padding: 4px 6px 8px; border-bottom: 1px solid rgba(128,128,128,0.18); margin-bottom: 6px; }',
        '.ag-acc-title { font-weight: 600; font-size: 12px; opacity: 0.78; letter-spacing: 0.02em; }',
        '.ag-acc-close { cursor:pointer; border:none; background:transparent; color:inherit; font-size:16px; line-height:1; opacity:0.6; padding:2px 6px; border-radius:6px; }',
        '.ag-acc-close:hover { opacity:1; background: rgba(128,128,128,0.16); }',
        '.ag-acc-list { max-height: 220px; overflow-y: auto; display:flex; flex-direction:column; gap:3px; }',
        '.ag-acc-item { display:flex; align-items:center; justify-content:space-between; padding: 7px 8px; border-radius: 9px; cursor: pointer; transition: background 0.12s; }',
        '.ag-acc-item:hover { background: rgba(0,0,0,0.05); }',
        '.ag-acc-left { display:flex; align-items:center; gap:9px; min-width:0; flex:1; }',
        '.ag-acc-avatar { width:28px; height:28px; border-radius:50%; background:#1a73e8; color:#fff; display:flex; align-items:center; justify-content:center; font-weight:600; font-size:12px; flex-shrink:0; }',
        '.ag-acc-meta { min-width:0; flex:1; }',
        '.ag-acc-name { font-weight:600; font-size:13px; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; display:flex; align-items:center; gap:6px; }',
        '.ag-acc-email { font-size:11px; opacity:0.68; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }',
        '.ag-acc-badge { font-size:10px; font-weight:600; padding:1px 6px; border-radius:999px; background:rgba(26,115,232,0.14); color:#1a73e8; }',
        '.ag-acc-del { border:none; background:transparent; color:inherit; opacity:0.4; cursor:pointer; font-size:14px; padding:2px 6px; border-radius:6px; }',
        '.ag-acc-del:hover { opacity:1; color:#d93025; background:rgba(217,48,37,0.1); }',
        '.ag-acc-footer { margin-top:8px; padding-top:8px; border-top:1px solid rgba(128,128,128,0.18); display:flex; gap:6px; }',
        '.ag-acc-input { flex:1; min-width:0; padding:6px 8px; border-radius:8px; border:1px solid rgba(128,128,128,0.3); font-size:12px; outline:none; background:#fff; color:#1f2328; }',
        '.ag-acc-save { border:none; background:#1a73e8; color:#fff; font-weight:600; font-size:12px; padding:6px 10px; border-radius:8px; cursor:pointer; white-space:nowrap; }',
        '.ag-acc-save:hover { background:#1557b0; }',
        '.ag-acc-status { font-size:11px; padding:6px 6px 2px; opacity:0.8; text-align:center; }',
        '#ag-cleaner-pill {',
        '  height: 22px; padding: 0 9px; border-radius: 999px;',
        '  display: inline-flex; align-items: center; gap: 5px; flex-shrink: 0;',
        '  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;',
        '  font-size: 11px; font-weight: 600; cursor: pointer;',
        '  background: rgba(128,128,128,0.10); color: inherit;',
        '  border: 1px solid rgba(128,128,128,0.22);',
        '  -webkit-app-region: no-drag; user-select: none; transition: background 0.12s;',
        '}',
        '#ag-cleaner-pill.ag-pill-floating {',
        '  position: fixed; top: 8px; z-index: 2147483645;',
        '}',
        '#ag-cleaner-pill:hover { background: rgba(128,128,128,0.18); }',
        '.ag-pill-dot { width: 7px; height: 7px; border-radius: 50%; background: #1a9e48; flex-shrink: 0; }',
        '.ag-pill-dot.warn { background: #e37400; }',
        '#ag-cleaner-panel {',
        '  position: fixed; top: 38px; z-index: 2147483646; width: 316px;',
        '  background: #ffffff; color: #1f2328; border: 1px solid rgba(0,0,0,0.09);',
        '  border-radius: 12px; box-shadow: 0 8px 28px rgba(0,0,0,0.12), 0 1px 3px rgba(0,0,0,0.06);',
        '  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;',
        '  font-size: 12.5px; padding: 12px; user-select: none;',
        '}',
        '.ag-cp-card { border: 1px solid rgba(0,0,0,0.08); border-radius: 10px; overflow: hidden; background: rgba(128,128,128,0.03); margin-bottom: 10px; }',
        '.ag-cp-row { display:flex; align-items:center; justify-content:space-between; gap: 8px; padding: 8px 10px; border-bottom: 1px solid rgba(0,0,0,0.06); }',
        '.ag-cp-row:last-child { border-bottom: none; }',
        '.ag-cp-lbl { font-size: 12px; font-weight: 500; opacity: 0.78; white-space: nowrap; }',
        '.ag-cp-right { display:flex; align-items:center; gap: 6px; min-width: 0; }',
        '.ag-cp-val { font-size: 11.5px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }',
        '.ag-cp-badges { display:flex; align-items:center; gap: 4px; flex-wrap: wrap; justify-content: flex-end; }',
        '.ag-cp-badge { font-size: 10.5px; font-weight: 600; padding: 2px 6px; border-radius: 999px; border: 1px solid transparent; }',
        '.ag-cp-badge.ok { color: #137333; background: rgba(26,158,72,0.10); border-color: rgba(26,158,72,0.22); }',
        '.ag-cp-badge.warn { color: #b45309; background: rgba(217,119,6,0.10); border-color: rgba(217,119,6,0.22); }',
        '.ag-cp-ping-btn { border: 1px solid rgba(0,0,0,0.12); background: transparent; color: inherit; border-radius: 6px; padding: 2px 7px; font-size: 10.5px; font-weight: 600; cursor: pointer; opacity: 0.85; }',
        '.ag-cp-ping-btn:hover { opacity: 1; background: rgba(26,115,232,0.10); border-color: rgba(26,115,232,0.35); color: #1a73e8; }',
        '.ag-cp-ok { color: #137333; }',
        '.ag-cp-warn { color: #b45309; }',
        '.ag-cp-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 6px; }',
        '.ag-cp-btn { border: 1px solid rgba(0,0,0,0.11); background: transparent; color: inherit; border-radius: 8px; padding: 7px 10px; font-size: 12px; font-weight: 500; cursor: pointer; text-align: center; transition: background 0.12s, border-color 0.12s; }',
        '.ag-cp-btn:hover { background: rgba(128,128,128,0.08); border-color: rgba(0,0,0,0.18); }',
        '.ag-cp-btn.primary { background: #1a73e8; color: #ffffff; border-color: #1a73e8; font-weight: 600; }',
        '.ag-cp-btn.primary:hover { background: #1558b0; border-color: #1558b0; }',
        '@media (prefers-color-scheme: dark) {',
        '  #ag-cleaner-pill { background: rgba(255,255,255,0.08); color: #e6edf3; border-color: rgba(255,255,255,0.14); }',
        '  #ag-cleaner-pill:hover { background: rgba(255,255,255,0.14); }',
        '  #ag-cleaner-panel { background: #1e1f22; color: #e6edf3; border-color: rgba(255,255,255,0.12); box-shadow: 0 12px 36px rgba(0,0,0,0.45); }',
        '  .ag-cp-card { border-color: rgba(255,255,255,0.10); background: rgba(255,255,255,0.02); }',
        '  .ag-cp-row { border-bottom-color: rgba(255,255,255,0.08); }',
        '  .ag-cp-badge.ok { color: #57d17f; background: rgba(87,209,127,0.12); border-color: rgba(87,209,127,0.25); }',
        '  .ag-cp-badge.warn { color: #fbbf24; background: rgba(251,191,36,0.12); border-color: rgba(251,191,36,0.25); }',
        '  .ag-cp-ok { color: #57d17f; }',
        '  .ag-cp-warn { color: #fbbf24; }',
        '  .ag-cp-btn, .ag-cp-ping-btn { border-color: rgba(255,255,255,0.14); }',
        '  .ag-cp-btn:hover { background: rgba(255,255,255,0.08); border-color: rgba(255,255,255,0.22); }',
        '}',
      ].join('\n');
      document.head.appendChild(style);
    }

    function closePopover() {
      if (popoverEl) {
        popoverEl.remove();
        popoverEl = null;
      }
    }

    let panelEl = null;
    function closePanel() {
      if (panelEl) {
        panelEl.remove();
        panelEl = null;
      }
    }

    async function renderCleanerPanel(pillRect) {
      ensureStyles();
      closePanel();
      closePopover();

      const panel = document.createElement('div');
      panel.id = 'ag-cleaner-panel';
      if (pillRect) {
        panel.style.top = Math.max(36, Math.round(pillRect.bottom + 8)) + 'px';
        panel.style.right = Math.max(12, Math.round(window.innerWidth - pillRect.right)) + 'px';
      } else {
        const isMac = /Mac/i.test(navigator.platform || '');
        panel.style.right = isMac ? '16px' : '128px';
      }
      panel.innerHTML = '<div class="ag-acc-hdr"><span class="ag-acc-title">Antigravity Cleaner</span><button class="ag-acc-close" title="Close">×</button></div><div class="ag-acc-status">Checking status...</div>';
      document.body.appendChild(panel);
      panelEl = panel;

      const draw = async (statusMsg) => {
        const st = await ipcRenderer.invoke('cleaner:get-status').catch(() => null);
        panel.innerHTML = '';

        const hdr = document.createElement('div');
        hdr.className = 'ag-acc-hdr';
        hdr.innerHTML = '<span class="ag-acc-title">Antigravity Cleaner</span><button class="ag-acc-close" title="Close">×</button>';
        hdr.querySelector('.ag-acc-close').addEventListener('click', (e) => { e.stopPropagation(); closePanel(); });
        panel.appendChild(hdr);

        const mkRow = (label, valText, ok) => {
          const r = document.createElement('div');
          r.className = 'ag-cp-row';
          r.innerHTML = '<span class="ag-cp-lbl"></span><span class="ag-cp-right"><span class="ag-cp-val"></span></span>';
          r.querySelector('.ag-cp-lbl').textContent = label;
          const vEl = r.querySelector('.ag-cp-val');
          vEl.textContent = valText;
          vEl.className += ok ? ' ag-cp-ok' : ' ag-cp-warn';
          return r;
        };

        if (st) {
          const card = document.createElement('div');
          card.className = 'ag-cp-card';

          const patchRow = document.createElement('div');
          patchRow.className = 'ag-cp-row';
          const pLbl = document.createElement('span');
          pLbl.className = 'ag-cp-lbl';
          pLbl.textContent = 'Patch Status';
          const badges = document.createElement('span');
          badges.className = 'ag-cp-badges';
          const mkBadge = (txt, ok) => {
            const b = document.createElement('span');
            b.className = 'ag-cp-badge ' + (ok ? 'ok' : 'warn');
            b.textContent = (ok ? '✓ ' : '! ') + txt;
            return b;
          };
          badges.appendChild(mkBadge('Core', st.corePatched));
          badges.appendChild(mkBadge('Enterprise', st.enterpriseActive));
          badges.appendChild(mkBadge('Shield', st.antiUpdate));
          patchRow.appendChild(pLbl);
          patchRow.appendChild(badges);
          card.appendChild(patchRow);

          const proxyRow = document.createElement('div');
          proxyRow.className = 'ag-cp-row';
          const prLbl = document.createElement('span');
          prLbl.className = 'ag-cp-lbl';
          prLbl.textContent = 'Smart Proxy';
          const prRight = document.createElement('span');
          prRight.className = 'ag-cp-right';
          const prVal = document.createElement('span');
          const smartProxyOn = st.smartProxyEnabled !== false;
          const applyPing = (p) => {
            if (!smartProxyOn || (p && p.smartProxyEnabled === false)) {
              prVal.className = 'ag-cp-val ag-cp-ok';
              prVal.textContent = p && p.pingMs ? ('Disabled · ' + p.pingMs + 'ms') : 'Disabled (Direct)';
            } else if (!p || !p.proxyOk) {
              prVal.className = 'ag-cp-val ag-cp-warn';
              prVal.textContent = 'Offline (' + ((p && p.proxyLabel) || st.proxyLabel) + ')';
            } else if (p.tunnelOk) {
              prVal.className = 'ag-cp-val ag-cp-ok';
              prVal.textContent = p.proxyLabel + ' · ' + p.pingMs + 'ms';
            } else {
              prVal.className = 'ag-cp-val ag-cp-warn';
              prVal.textContent = p.proxyLabel + ' · No Tunnel';
            }
          };
          applyPing(st);
          const toggleProxyBtn = document.createElement('button');
          toggleProxyBtn.type = 'button';
          toggleProxyBtn.className = 'ag-cp-ping-btn';
          toggleProxyBtn.textContent = smartProxyOn ? 'Off' : 'On';
          toggleProxyBtn.title = smartProxyOn
            ? 'Disable Smart Proxy (use Direct / DNS mode)'
            : 'Enable Smart Proxy (route through local proxy apps)';
          toggleProxyBtn.addEventListener('mousedown', (e) => { e.stopPropagation(); });
          toggleProxyBtn.addEventListener('click', async (e) => {
            e.preventDefault();
            e.stopPropagation();
            toggleProxyBtn.textContent = '...';
            const res = await ipcRenderer.invoke('cleaner:toggle-smart-proxy', !smartProxyOn).catch(() => null);
            await draw(res && res.ok ? res.msg : ('Error: ' + ((res && res.error) || 'failed')));
          });
          const pingBtn = document.createElement('button');
          pingBtn.type = 'button';
          pingBtn.className = 'ag-cp-ping-btn';
          pingBtn.textContent = 'Ping';
          pingBtn.title = smartProxyOn ? 'Test proxy latency to Google API' : 'Test direct latency to Google API';
          let pinging = false;
          pingBtn.addEventListener('mousedown', (e) => { e.stopPropagation(); });
          pingBtn.addEventListener('click', async (e) => {
            e.preventDefault();
            e.stopPropagation();
            if (pinging) return;
            pinging = true;
            pingBtn.textContent = '...';
            const res = await ipcRenderer.invoke('cleaner:ping-proxy').catch(() => null);
            applyPing(res);
            pingBtn.textContent = 'Ping';
            pinging = false;
          });
          prRight.appendChild(prVal);
          prRight.appendChild(toggleProxyBtn);
          prRight.appendChild(pingBtn);
          proxyRow.appendChild(prLbl);
          proxyRow.appendChild(prRight);
          card.appendChild(proxyRow);

          const accText = st.activeEmail ? maskEmail(st.activeEmail) : 'Not signed in';
          card.appendChild(mkRow('Account (' + st.savedCount + ' saved)', accText, Boolean(st.activeEmail)));
          panel.appendChild(card);
        }

        const grid = document.createElement('div');
        grid.className = 'ag-cp-grid';

        const accBtn = document.createElement('button');
        accBtn.className = 'ag-cp-btn primary';
        accBtn.textContent = 'Switch Account';
        accBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          const r = panel.getBoundingClientRect();
          closePanel();
          renderPopover({ left: r.left, top: r.bottom + 260 });
        });

        const cleanBtn = document.createElement('button');
        cleanBtn.className = 'ag-cp-btn';
        cleanBtn.textContent = 'Clean Cache';
        cleanBtn.addEventListener('click', async (e) => {
          e.stopPropagation();
          cleanBtn.textContent = 'Cleaning...';
          const res = await ipcRenderer.invoke('cleaner:run-action', 'clean');
          await draw(res && res.ok ? res.msg : ('Error: ' + ((res && res.error) || 'failed')));
        });

        const patchBtn = document.createElement('button');
        patchBtn.className = 'ag-cp-btn';
        patchBtn.textContent = 'Patch & Fix';
        patchBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          panel.innerHTML = '';
          const hdr2 = document.createElement('div');
          hdr2.className = 'ag-acc-hdr';
          hdr2.innerHTML = '<span class="ag-acc-title">Confirm Patch & Restart</span><button class="ag-acc-close" title="Close">×</button>';
          hdr2.querySelector('.ag-acc-close').addEventListener('click', (ev) => { ev.stopPropagation(); closePanel(); });
          panel.appendChild(hdr2);

          const msg = document.createElement('div');
          msg.className = 'ag-acc-status';
          msg.style.textAlign = 'left';
          msg.style.padding = '8px 6px';
          msg.innerHTML = 'Apply Core &amp; ASAR patches and restart?<br><span style="opacity:0.75">Your current login and saved accounts stay intact.</span>';
          panel.appendChild(msg);

          const btns = document.createElement('div');
          btns.className = 'ag-acc-footer';
          btns.style.justifyContent = 'flex-end';

          const noBtn = document.createElement('button');
          noBtn.className = 'ag-acc-input';
          noBtn.style.flex = '0 0 auto';
          noBtn.style.cursor = 'pointer';
          noBtn.textContent = 'No';
          noBtn.addEventListener('click', (ev) => {
            ev.stopPropagation();
            draw('');
          });

          const yesBtn = document.createElement('button');
          yesBtn.className = 'ag-acc-save';
          yesBtn.textContent = 'Yes, Patch & Restart';
          yesBtn.addEventListener('click', async (ev) => {
            ev.stopPropagation();
            panel.innerHTML = '<div class="ag-acc-status">Applying patches and restarting...</div>';
            const res = await ipcRenderer.invoke('cleaner:run-action', 'patch');
            if (res && !res.ok) {
              await draw('Error: ' + res.error);
            }
          });

          btns.appendChild(noBtn);
          btns.appendChild(yesBtn);
          panel.appendChild(btns);
        });

        const guiBtn = document.createElement('button');
        guiBtn.className = 'ag-cp-btn';
        guiBtn.textContent = 'Open Cleaner GUI';
        guiBtn.addEventListener('click', async (e) => {
          e.stopPropagation();
          const res = await ipcRenderer.invoke('cleaner:run-action', 'gui');
          await draw(res && res.ok ? res.msg : ('Error: ' + ((res && res.error) || 'failed')));
        });

        grid.appendChild(accBtn);
        grid.appendChild(patchBtn);
        grid.appendChild(cleanBtn);
        grid.appendChild(guiBtn);
        panel.appendChild(grid);

        if (statusMsg) {
          const msgEl = document.createElement('div');
          msgEl.className = 'ag-acc-status';
          msgEl.textContent = statusMsg;
          panel.appendChild(msgEl);
        }
      };

      await draw('');
    }

    function findTitlebarRightContainer() {
      try {
        const candidates = document.querySelectorAll('button, [role="button"]');
        for (const el of candidates) {
          if (el.closest('#ag-cleaner-pill') || el.closest('#ag-cleaner-panel')) continue;
          const r = el.getBoundingClientRect();
          if (r.width > 0 && r.height > 0 && r.top >= 0 && r.bottom <= 44 && r.right > window.innerWidth - 220) {
            let p = el.parentElement;
            for (let i = 0; i < 4 && p && p !== document.body; i++) {
              const cs = window.getComputedStyle(p);
              const pr = p.getBoundingClientRect();
              if (cs.display.includes('flex') && pr.height <= 48 && pr.width < window.innerWidth * 0.65 && p.children.length >= 2) {
                return p;
              }
              p = p.parentElement;
            }
          }
        }
      } catch (_) {}
      return null;
    }

    function ensureCleanerPill() {
      if (!document.body) return;
      ensureStyles();
      let pill = document.getElementById('ag-cleaner-pill');
      const container = findTitlebarRightContainer();

      if (!pill) {
        pill = document.createElement('div');
        pill.id = 'ag-cleaner-pill';
        pill.innerHTML = '<span class="ag-pill-dot"></span><span>Cleaner</span>';
        pill.title = 'Antigravity Cleaner — Patch, Proxy & Accounts';
        pill.addEventListener('click', (e) => {
          e.stopPropagation();
          if (panelEl) {
            closePanel();
          } else {
            renderCleanerPanel(pill.getBoundingClientRect());
          }
        });
        ipcRenderer.invoke('cleaner:get-status').then((st) => {
          if (!st) return;
          const dot = pill.querySelector('.ag-pill-dot');
          if (dot) {
            dot.className = (st.corePatched && st.proxyOk) ? 'ag-pill-dot' : 'ag-pill-dot warn';
          }
        }).catch(() => {});
      }

      if (container) {
        if (pill.parentElement !== container) {
          pill.classList.remove('ag-pill-floating');
          pill.style.right = '';
          pill.style.marginRight = '6px';
          container.insertBefore(pill, container.firstChild);
        }
      } else if (!pill.parentElement) {
        pill.classList.add('ag-pill-floating');
        const isMac = /Mac/i.test(navigator.platform || '');
        pill.style.right = isMac ? '16px' : '128px';
        document.body.appendChild(pill);
      }
    }

    if (ENABLE_PANEL) {
      if (document.body) ensureCleanerPill();
      else window.addEventListener('DOMContentLoaded', ensureCleanerPill);
      setInterval(ensureCleanerPill, 2500);
    }

    async function renderPopover(anchorRect) {
      ensureStyles();
      closePopover();

      const pop = document.createElement('div');
      pop.id = 'ag-cleaner-acc-popover';
      pop.innerHTML = '<div class="ag-acc-hdr"><span class="ag-acc-title">Saved Accounts</span><button class="ag-acc-close" title="Close">×</button></div><div class="ag-acc-status">Loading accounts...</div>';
      document.body.appendChild(pop);
      popoverEl = pop;

      const left = Math.min(Math.max(12, anchorRect.left), window.innerWidth - 324);
      const top = Math.max(12, anchorRect.top - 12);
      pop.style.left = left + 'px';
      pop.style.bottom = Math.max(12, window.innerHeight - top) + 'px';

      pop.querySelector('.ag-acc-close').addEventListener('click', (e) => {
        e.stopPropagation();
        closePopover();
      });

      const loadAndDraw = async (statusMsg) => {
        const data = await ipcRenderer.invoke('cleaner:list-accounts');
        const accounts = (data && data.accounts) || [];
        const activeEmail = (data && data.activeEmail) || cachedActiveEmail || '';
        cachedActiveEmail = activeEmail;

        const suggestedName = activeEmail ? activeEmail.split('@')[0].replace(/[^a-zA-Z0-9_-]/g, '_') : 'account-1';

        pop.innerHTML = '';
        const hdr = document.createElement('div');
        hdr.className = 'ag-acc-hdr';
        hdr.innerHTML = '<span class="ag-acc-title">Switch Account</span><div style="display:flex;align-items:center;gap:4px;"><button class="ag-acc-mask" title="Toggle email privacy mask" style="border:none;background:rgba(128,128,128,0.14);color:inherit;font-weight:600;font-size:11px;padding:3px 7px;border-radius:6px;cursor:pointer;"></button><button class="ag-acc-add" title="Sign in to a new account" style="border:none;background:rgba(26,115,232,0.12);color:#1a73e8;font-weight:600;font-size:11px;padding:3px 8px;border-radius:6px;cursor:pointer;">+ Add</button><button class="ag-acc-close" title="Close">×</button></div>';
        const maskBtn = hdr.querySelector('.ag-acc-mask');
        maskBtn.textContent = maskEmailsEnabled ? '🙈' : '👁';
        maskBtn.addEventListener('click', (e) => {
          e.stopPropagation();
          maskEmailsEnabled = !maskEmailsEnabled;
          try { window.localStorage && window.localStorage.setItem('ag_cleaner_mask_emails', maskEmailsEnabled ? '1' : '0'); } catch (_) {}
          loadAndDraw('');
        });
        hdr.querySelector('.ag-acc-close').addEventListener('click', (e) => { e.stopPropagation(); closePopover(); });
        hdr.querySelector('.ag-acc-add').addEventListener('click', (e) => {
          e.stopPropagation();
          pop.innerHTML = '';
          const hdr2 = document.createElement('div');
          hdr2.className = 'ag-acc-hdr';
          hdr2.innerHTML = '<span class="ag-acc-title">Add New Account</span><button class="ag-acc-close" title="Close">×</button>';
          hdr2.querySelector('.ag-acc-close').addEventListener('click', (ev) => { ev.stopPropagation(); closePopover(); });
          pop.appendChild(hdr2);

          const msg = document.createElement('div');
          msg.className = 'ag-acc-status';
          msg.style.textAlign = 'left';
          msg.style.padding = '8px 6px';
          msg.innerHTML = 'Restart to sign in with another Google account?<br><span style="opacity:0.75">Your saved accounts stay safe. After signing in, click <b>+ Save</b>.</span>';
          pop.appendChild(msg);

          const btns = document.createElement('div');
          btns.className = 'ag-acc-footer';
          btns.style.justifyContent = 'flex-end';

          const noBtn = document.createElement('button');
          noBtn.className = 'ag-acc-input';
          noBtn.style.flex = '0 0 auto';
          noBtn.style.cursor = 'pointer';
          noBtn.textContent = 'No';
          noBtn.addEventListener('click', (ev) => {
            ev.stopPropagation();
            loadAndDraw('');
          });

          const yesBtn = document.createElement('button');
          yesBtn.className = 'ag-acc-save';
          yesBtn.textContent = 'Yes, Continue';
          yesBtn.addEventListener('click', async (ev) => {
            ev.stopPropagation();
            pop.innerHTML = '<div class="ag-acc-status">Opening sign-in screen...</div>';
            await ipcRenderer.invoke('cleaner:add-account');
          });

          btns.appendChild(noBtn);
          btns.appendChild(yesBtn);
          pop.appendChild(btns);
        });
        pop.appendChild(hdr);

        const listEl = document.createElement('div');
        listEl.className = 'ag-acc-list';

        if (accounts.length === 0) {
          const empty = document.createElement('div');
          empty.className = 'ag-acc-status';
          empty.textContent = 'No saved accounts yet. Save your current account below.';
          listEl.appendChild(empty);
        } else {
          for (const acc of accounts) {
            const item = document.createElement('div');
            item.className = 'ag-acc-item';
            const isActive = activeEmail && acc.email && acc.email.toLowerCase() === activeEmail.toLowerCase();
            const initial = (acc.email || acc.name || '?')[0].toUpperCase();

            const leftDiv = document.createElement('div');
            leftDiv.className = 'ag-acc-left';
            leftDiv.innerHTML =
              '<div class="ag-acc-avatar"></div>' +
              '<div class="ag-acc-meta">' +
              '  <div class="ag-acc-name"><span class="ag-acc-n"></span></div>' +
              '  <div class="ag-acc-email"></div>' +
              '</div>';
            leftDiv.querySelector('.ag-acc-avatar').textContent = initial;
            leftDiv.querySelector('.ag-acc-n').textContent = acc.name;
            if (isActive) {
              const badge = document.createElement('span');
              badge.className = 'ag-acc-badge';
              badge.textContent = 'Active';
              leftDiv.querySelector('.ag-acc-name').appendChild(badge);
            }
            leftDiv.querySelector('.ag-acc-email').textContent = acc.email ? maskEmail(acc.email) : acc.source;

            const delBtn = document.createElement('button');
            delBtn.className = 'ag-acc-del';
            delBtn.title = 'Remove saved profile';
            delBtn.textContent = '×';
            delBtn.addEventListener('click', async (e) => {
              e.stopPropagation();
              await ipcRenderer.invoke('cleaner:delete-account', acc.name);
              await loadAndDraw('Removed ' + acc.name);
            });

            item.addEventListener('click', (e) => {
              e.stopPropagation();
              pop.innerHTML = '';
              const hdr2 = document.createElement('div');
              hdr2.className = 'ag-acc-hdr';
              hdr2.innerHTML = '<span class="ag-acc-title">Confirm Switch</span><button class="ag-acc-close" title="Close">×</button>';
              hdr2.querySelector('.ag-acc-close').addEventListener('click', (ev) => { ev.stopPropagation(); closePopover(); });
              pop.appendChild(hdr2);

              const msg = document.createElement('div');
              msg.className = 'ag-acc-status';
              msg.style.textAlign = 'left';
              msg.style.padding = '8px 6px';
              msg.innerHTML = 'Switch to <b></b>?<br><span style="opacity:0.75">Antigravity will restart to apply the session.</span>';
              msg.querySelector('b').textContent = acc.email ? maskEmail(acc.email) : acc.name;
              pop.appendChild(msg);

              const btns = document.createElement('div');
              btns.className = 'ag-acc-footer';
              btns.style.justifyContent = 'flex-end';

              const noBtn = document.createElement('button');
              noBtn.className = 'ag-acc-input';
              noBtn.style.flex = '0 0 auto';
              noBtn.style.cursor = 'pointer';
              noBtn.textContent = 'No';
              noBtn.addEventListener('click', (ev) => {
                ev.stopPropagation();
                loadAndDraw('');
              });

              const yesBtn = document.createElement('button');
              yesBtn.className = 'ag-acc-save';
              yesBtn.textContent = 'Yes, Restart & Switch';
              yesBtn.addEventListener('click', async (ev) => {
                ev.stopPropagation();
                pop.innerHTML = '<div class="ag-acc-status">Switching to <b></b> and restarting...</div>';
                pop.querySelector('b').textContent = acc.email ? maskEmail(acc.email) : acc.name;
                const res = await ipcRenderer.invoke('cleaner:switch-account', acc.name);
                if (res && !res.ok) {
                  await loadAndDraw('Error: ' + res.error);
                }
              });

              btns.appendChild(noBtn);
              btns.appendChild(yesBtn);
              pop.appendChild(btns);
            });

            item.appendChild(leftDiv);
            item.appendChild(delBtn);
            listEl.appendChild(item);
          }
        }
        pop.appendChild(listEl);

        if (statusMsg) {
          const st = document.createElement('div');
          st.className = 'ag-acc-status';
          st.textContent = statusMsg;
          pop.appendChild(st);
        }

        const footer = document.createElement('div');
        footer.className = 'ag-acc-footer';
        const input = document.createElement('input');
        input.className = 'ag-acc-input';
        input.placeholder = 'Profile name...';
        input.value = suggestedName;
        input.addEventListener('click', (e) => e.stopPropagation());

        const saveBtn = document.createElement('button');
        saveBtn.className = 'ag-acc-save';
        saveBtn.textContent = '+ Save';
        saveBtn.addEventListener('click', async (e) => {
          e.stopPropagation();
          const name = input.value.trim();
          if (!name) return;
          saveBtn.disabled = true;
          saveBtn.textContent = 'Saving...';
          const res = await ipcRenderer.invoke('cleaner:save-account', name);
          if (res && res.ok) {
            await loadAndDraw('Saved "' + name + '"');
          } else {
            await loadAndDraw('Save failed: ' + ((res && res.error) || 'unknown error'));
          }
        });

        footer.appendChild(input);
        footer.appendChild(saveBtn);
        pop.appendChild(footer);
      };

      await loadAndDraw('');
    }

    function matchesProfileCard(target) {
      if (!target || !(target instanceof Element)) return null;
      if (target.closest('#ag-cleaner-acc-popover') || target.closest('#ag-cleaner-panel') || target.closest('#ag-cleaner-pill')) return null;

      let cur = target;
      const localPrefix = cachedActiveEmail ? cachedActiveEmail.split('@')[0] : '';
      for (let i = 0; i < 6 && cur && cur !== document.body; i++) {
        const txt = (cur.textContent || '').trim();
        if (txt.length > 0 && txt.length < 120) {
          if (EMAIL_RE.test(txt) || MASKED_EMAIL_RE.test(txt) || TRUNCATED_EMAIL_RE.test(txt)) return cur;
          if (localPrefix && localPrefix.length >= 5 && txt.toLowerCase().includes(localPrefix.toLowerCase())) {
            return cur;
          }
        }
        cur = cur.parentElement;
      }
      return null;
    }

    document.addEventListener('click', (e) => {
      if (panelEl && !e.target.closest('#ag-cleaner-panel') && !e.target.closest('#ag-cleaner-pill')) {
        closePanel();
      }
      if (popoverEl && !e.target.closest('#ag-cleaner-acc-popover')) {
        closePopover();
        return;
      }
      if (!ENABLE_ACC_POPOVER) return;
      const card = matchesProfileCard(e.target);
      if (card) {
        e.preventDefault();
        e.stopPropagation();
        closePanel();
        renderPopover(card.getBoundingClientRect());
      }
    }, true);

    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        closePopover();
        closePanel();
      }
    }, true);
  } catch (_) {}
})();
` + "\n" + multiAccountPreloadEnd + "\n"
}

func stripInjectedBlock(src []byte, startMarker, endMarker string) []byte {
	s := string(src)
	for {
		idxStart := strings.Index(s, startMarker)
		if idxStart == -1 {
			break
		}
		idxEnd := strings.Index(s[idxStart:], endMarker)
		if idxEnd == -1 {
			break
		}
		endPos := idxStart + idxEnd + len(endMarker)
		// Also trim leading "\n;\n" if present
		trimStart := idxStart
		if trimStart >= 3 && s[trimStart-3:trimStart] == "\n;\n" {
			trimStart -= 3
		}
		if endPos < len(s) && s[endPos] == '\n' {
			endPos++
		}
		s = s[:trimStart] + s[endPos:]
	}
	return []byte(s)
}

// PatchAsarMultiAccount injects the in-app multi-account switcher UI & IPC into app.asar,
// honoring AG_CLEANER_NO_UI, AG_CLEANER_NO_PANEL, and AG_CLEANER_NO_ACCOUNT_POPOVER.
func PatchAsarMultiAccount(asarPath string) (string, error) {
	return PatchAsarMultiAccountWithOptions(asarPath, MultiAccountUIOptionsFromEnv())
}

// PatchAsarMultiAccountWithOptions injects (or strips, when opted out) the in-app
// Cleaner panel and Switch Account popover in app.asar while keeping the remark-gfm fix active.
func PatchAsarMultiAccountWithOptions(asarPath string, opts MultiAccountUIOptions) (string, error) {
	if asarPath == "" {
		asarPath = FindAntigravityAsar()
		if asarPath == "" {
			return "", fmt.Errorf("Antigravity app.asar not found")
		}
	}

	raw, err := os.ReadFile(asarPath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", asarPath, err)
	}

	archive, err := ParseAsar(raw)
	if err != nil {
		return "", fmt.Errorf("failed to parse %s: %w", filepath.Base(asarPath), err)
	}

	mainJS, err := archive.ReadFile("dist/main.js")
	if err != nil {
		return "", fmt.Errorf("dist/main.js not found in %s: %w", filepath.Base(asarPath), err)
	}
	preloadJS, err := archive.ReadFile("dist/preload.js")
	if err != nil {
		return "", fmt.Errorf("dist/preload.js not found in %s: %w", filepath.Base(asarPath), err)
	}

	if _, err := BackupFile(asarPath); err != nil {
		return "", fmt.Errorf("backup failed: %w", err)
	}

	cleanerExec, _ := os.Executable()
	cleanMain := stripInjectedBlock(mainJS, multiAccountMainStart, multiAccountMainEnd)
	cleanPreload := stripInjectedBlock(preloadJS, multiAccountPreloadStart, multiAccountPreloadEnd)
	cleanPreload = stripInjectedBlock(cleanPreload, remarkGfmPreloadStart, remarkGfmPreloadEnd)

	disableAll := opts.DisableAll || (opts.DisablePanel && opts.DisableAccountPopover)

	newMain := cleanMain
	newPreload := append(cleanPreload, []byte(buildRemarkGfmPreloadScript())...)
	if !disableAll {
		newMain = append(cleanMain, []byte(buildMultiAccountMainScript(cleanerExec))...)
		newPreload = append(newPreload, []byte(buildMultiAccountPreloadScript(opts))...)
	}

	if err := archive.WriteFile("dist/main.js", newMain); err != nil {
		return "", fmt.Errorf("failed to update dist/main.js: %w", err)
	}
	if err := archive.WriteFile("dist/preload.js", newPreload); err != nil {
		return "", fmt.Errorf("failed to update dist/preload.js: %w", err)
	}

	rebuilt, err := archive.Build()
	if err != nil {
		return "", fmt.Errorf("failed to rebuild %s: %w", filepath.Base(asarPath), err)
	}

	if err := AtomicWrite(asarPath, rebuilt); err != nil {
		return "", fmt.Errorf("failed to write patched %s: %w", filepath.Base(asarPath), err)
	}

	if err := SyncAsarIntegrity(asarPath); err != nil {
		return "", fmt.Errorf("failed to sync ASAR integrity for %s: %w", filepath.Base(asarPath), err)
	}

	if disableAll {
		return fmt.Sprintf("Disabled in-app Cleaner UI in %s (opt-out active)", filepath.Base(asarPath)), nil
	}
	var disabled []string
	if opts.DisablePanel {
		disabled = append(disabled, "panel disabled")
	}
	if opts.DisableAccountPopover {
		disabled = append(disabled, "account popover disabled")
	}
	if len(disabled) > 0 {
		return fmt.Sprintf("Successfully injected in-app Multi-Account Switcher into %s (%s)", filepath.Base(asarPath), strings.Join(disabled, ", ")), nil
	}
	return fmt.Sprintf("Successfully injected in-app Multi-Account Switcher into %s", filepath.Base(asarPath)), nil
}
