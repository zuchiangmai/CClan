// cclan in the browser: the worker that runs it.
//
// This worker is a small kernel for one program. It keeps a file system in
// memory, gives it to Go's WebAssembly runtime through the Node-style `fs`,
// `process` and `path` objects Go's syscall/js expects, and keeps cclan
// resident: the module is compiled once, the Go runtime starts once, and
// every command line is a call into it that takes milliseconds. Programs
// cclan would start (clan, git) go to the `cclan web` the page came from,
// over POST api/exec, and stream back.
//
// Messages in:  init, run, cancel, fs
// Messages out: ready, out, exit, fsr, crashed, saved
"use strict";

// ---------------------------------------------------------------- file system

const S_IFDIR = 0o040000, S_IFREG = 0o100000;
const O = { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 };
const enc = new TextEncoder();
const dec = new TextDecoder();
let ino = 1;

function mkdirNode() { return { dir: new Map(), mtime: Date.now(), ino: ino++, mode: 0o755 }; }
function mkfileNode(data) { return { data: data || new Uint8Array(0), size: data ? data.length : 0, mtime: Date.now(), ino: ino++, mode: 0o644 }; }

let rootNode = mkdirNode();
let cwd = "/";
let dirty = false;

function fsError(code, path) {
  const e = new Error(code + ": " + path);
  e.code = code;
  return e;
}

function normalize(p) {
  const out = [];
  for (const part of p.split("/")) {
    if (part === "" || part === ".") continue;
    if (part === "..") out.pop(); else out.push(part);
  }
  return "/" + out.join("/");
}

function resolve(...ps) {
  let p = cwd;
  for (const q of ps) {
    if (q === undefined || q === null || q === "") continue;
    p = q.startsWith("/") ? q : p + "/" + q;
  }
  return normalize(p);
}

function lookup(p) {
  p = resolve(p);
  let n = rootNode;
  if (p === "/") return n;
  for (const part of p.slice(1).split("/")) {
    if (!n.dir) throw fsError("ENOTDIR", p);
    n = n.dir.get(part);
    if (!n) throw fsError("ENOENT", p);
  }
  return n;
}

function parentOf(p) {
  p = resolve(p);
  const i = p.lastIndexOf("/");
  const parent = lookup(p.slice(0, i) || "/");
  if (!parent.dir) throw fsError("ENOTDIR", p);
  return [parent, p.slice(i + 1)];
}

function ensureDir(p) {
  let n = rootNode;
  for (const part of resolve(p).slice(1).split("/").filter(Boolean)) {
    let next = n.dir.get(part);
    if (!next) { next = mkdirNode(); n.dir.set(part, next); }
    if (!next.dir) throw fsError("ENOTDIR", p);
    n = next;
  }
  return n;
}

function writeFile(p, data) {
  const [parent, name] = parentOf(p);
  const bytes = typeof data === "string" ? enc.encode(data) : data;
  let n = parent.dir.get(name);
  if (n && n.dir) throw fsError("EISDIR", p);
  if (!n) { n = mkfileNode(); parent.dir.set(name, n); }
  n.data = bytes; n.size = bytes.length; n.mtime = Date.now();
  dirty = true;
}

function readFile(p) {
  const n = lookup(p);
  if (n.dir) throw fsError("EISDIR", p);
  return n.data.subarray(0, n.size);
}

function stats(n) {
  const isDir = !!n.dir;
  return {
    dev: 1, ino: n.ino, mode: (isDir ? S_IFDIR : S_IFREG) | n.mode, nlink: 1, uid: 1000, gid: 1000, rdev: 0,
    size: isDir ? 4096 : n.size, blksize: 4096, blocks: Math.ceil((isDir ? 4096 : n.size) / 512),
    atimeMs: n.mtime, mtimeMs: n.mtime, ctimeMs: n.mtime,
    isDirectory: () => isDir, isFile: () => !isDir, isSymbolicLink: () => false,
  };
}

// Open files: fd => {node, pos, append, path}
const fds = new Map();
let nextFd = 3;
let stdoutSink = null; // where fd 1 and 2 go while a command runs

function grow(n, need) {
  if (need <= n.data.length) return;
  const next = new Uint8Array(Math.max(need, n.data.length * 2, 256));
  next.set(n.data.subarray(0, n.size));
  n.data = next;
}

// The Node-style fs Go's syscall package calls. Every call takes a callback
// last and answers it at once: the file system is memory.
function call(cb, f) {
  let v;
  try { v = f(); } catch (e) { if (!e.code) e.code = "EIO"; cb(e); return; }
  cb(null, v);
}

const nodeFS = {
  constants: O,
  writeSync(fd, buf) {
    if ((fd === 1 || fd === 2) && stdoutSink) stdoutSink(fd, buf.slice());
    else if (fd === 1 || fd === 2) console.log(dec.decode(buf));
    return buf.length;
  },
  write(fd, buf, offset, length, position, cb) {
    if (fd === 1 || fd === 2) { nodeFS.writeSync(fd, buf.subarray(offset, offset + length)); cb(null, length); return; }
    call(cb, () => {
      const f = fds.get(fd);
      if (!f) throw fsError("EBADF", String(fd));
      if (f.node.dir) throw fsError("EISDIR", f.path);
      let pos = position !== null && position !== undefined ? position : f.append ? f.node.size : f.pos;
      grow(f.node, pos + length);
      f.node.data.set(buf.subarray(offset, offset + length), pos);
      f.node.size = Math.max(f.node.size, pos + length);
      f.node.mtime = Date.now();
      if (position === null || position === undefined) f.pos = pos + length;
      dirty = true;
      return length;
    });
  },
  read(fd, buf, offset, length, position, cb) {
    call(cb, () => {
      if (fd === 0) return 0;
      const f = fds.get(fd);
      if (!f) throw fsError("EBADF", String(fd));
      if (f.node.dir) throw fsError("EISDIR", f.path);
      const pos = position !== null && position !== undefined ? position : f.pos;
      const n = Math.max(0, Math.min(length, f.node.size - pos));
      buf.set(f.node.data.subarray(pos, pos + n), offset);
      if (position === null || position === undefined) f.pos = pos + n;
      return n;
    });
  },
  open(path, flags, mode, cb) {
    call(cb, () => {
      path = resolve(path);
      let n, created = false;
      try { n = lookup(path); } catch (e) {
        if (e.code !== "ENOENT" || !(flags & O.O_CREAT)) throw e;
        const [parent, name] = parentOf(path);
        n = mkfileNode();
        n.mode = (mode || 0o644) & 0o777;
        parent.dir.set(name, n);
        dirty = true;
        created = true;
      }
      if ((flags & O.O_CREAT) && (flags & O.O_EXCL) && !created) throw fsError("EEXIST", path);
      if ((flags & O.O_DIRECTORY) && !n.dir) throw fsError("ENOTDIR", path);
      if (n.dir && (flags & 3)) throw fsError("EISDIR", path);
      if (flags & O.O_TRUNC && !n.dir) { n.size = 0; n.mtime = Date.now(); dirty = true; }
      const fd = nextFd++;
      fds.set(fd, { node: n, pos: 0, append: !!(flags & O.O_APPEND), path });
      return fd;
    });
  },
  close(fd, cb) { call(cb, () => { fds.delete(fd); }); },
  fsync(fd, cb) { cb(null); },
  fstat(fd, cb) {
    call(cb, () => {
      if (fd <= 2) return Object.assign(stats(mkfileNode()), { mode: 0o020000 | 0o620, isDirectory: () => false });
      const f = fds.get(fd);
      if (!f) throw fsError("EBADF", String(fd));
      return stats(f.node);
    });
  },
  stat(path, cb) { call(cb, () => stats(lookup(path))); },
  lstat(path, cb) { call(cb, () => stats(lookup(path))); },
  readdir(path, cb) {
    call(cb, () => {
      const n = lookup(path);
      if (!n.dir) throw fsError("ENOTDIR", path);
      return [...n.dir.keys()].sort();
    });
  },
  mkdir(path, perm, cb) {
    call(cb, () => {
      const [parent, name] = parentOf(path);
      if (parent.dir.has(name)) throw fsError("EEXIST", path);
      parent.dir.set(name, mkdirNode());
      dirty = true;
    });
  },
  rmdir(path, cb) {
    call(cb, () => {
      const [parent, name] = parentOf(path);
      const n = parent.dir.get(name);
      if (!n) throw fsError("ENOENT", path);
      if (!n.dir) throw fsError("ENOTDIR", path);
      if (n.dir.size) throw fsError("ENOTEMPTY", path);
      parent.dir.delete(name);
      dirty = true;
    });
  },
  unlink(path, cb) {
    call(cb, () => {
      const [parent, name] = parentOf(path);
      const n = parent.dir.get(name);
      if (!n) throw fsError("ENOENT", path);
      if (n.dir) throw fsError("EISDIR", path);
      parent.dir.delete(name);
      dirty = true;
    });
  },
  rename(from, to, cb) {
    call(cb, () => {
      const [pf, nf] = parentOf(from);
      const n = pf.dir.get(nf);
      if (!n) throw fsError("ENOENT", from);
      const [pt, nt] = parentOf(to);
      const old = pt.dir.get(nt);
      if (old && old.dir && old.dir.size) throw fsError("ENOTEMPTY", to);
      pf.dir.delete(nf);
      pt.dir.set(nt, n);
      dirty = true;
    });
  },
  chmod(path, mode, cb) { call(cb, () => { lookup(path).mode = mode & 0o777; }); },
  fchmod(fd, mode, cb) { call(cb, () => { const f = fds.get(fd); if (!f) throw fsError("EBADF", String(fd)); f.node.mode = mode & 0o777; }); },
  chown(path, uid, gid, cb) { call(cb, () => { lookup(path); }); },
  fchown(fd, uid, gid, cb) { cb(null); },
  lchown(path, uid, gid, cb) { call(cb, () => { lookup(path); }); },
  utimes(path, atime, mtime, cb) { call(cb, () => { lookup(path).mtime = mtime * 1000; }); },
  truncate(path, len, cb) { call(cb, () => { const n = lookup(path); grow(n, len); n.size = len; dirty = true; }); },
  ftruncate(fd, len, cb) { call(cb, () => { const f = fds.get(fd); if (!f) throw fsError("EBADF", String(fd)); grow(f.node, len); f.node.size = len; dirty = true; }); },
  readlink(path, cb) { cb(fsError("EINVAL", path)); },
  link(path, link, cb) { cb(fsError("ENOSYS", path)); },
  symlink(path, link, cb) { cb(fsError("ENOSYS", path)); },
};

self.fs = nodeFS;
self.process = {
  getuid: () => 1000, getgid: () => 1000, geteuid: () => 1000, getegid: () => 1000,
  getgroups: () => [1000], pid: 42, ppid: 1, umask: () => 0o022,
  cwd: () => cwd,
  chdir: (p) => { const n = lookup(p); if (!n.dir) throw fsError("ENOTDIR", p); cwd = resolve(p); },
};
self.path = { resolve: (...ps) => resolve(...ps) };

// ------------------------------------------------------------- the snapshot

// load replaces the file system with files {relative path: text} under mount.
function load(mount, files, dirs) {
  rootNode = mkdirNode();
  ensureDir("/home/you");
  ensureDir(mount);
  for (const [rel, text] of Object.entries(files || {})) {
    const p = mount + "/" + rel;
    ensureDir(p.slice(0, p.lastIndexOf("/")));
    writeFile(p, text);
  }
  for (const d of dirs || []) ensureDir(mount + "/" + d);
  cwd = mount;
  dirty = false;
}

// dump returns every file under p as {relative path: Uint8Array}, and the
// empty directories.
function dump(p) {
  const files = {}, dirs = [];
  const walk = (n, rel) => {
    if (!n.dir) { files[rel] = n.data.slice(0, n.size); return; }
    if (rel && n.dir.size === 0) dirs.push(rel);
    for (const [name, child] of n.dir) walk(child, rel ? rel + "/" + name : name);
  };
  walk(lookup(p), "");
  return { files, dirs };
}

// Persistence, for a federation that lives only in this browser.
let persistKey = "";
function idb() {
  return new Promise((ok, bad) => {
    const r = indexedDB.open("cclan", 1);
    r.onupgradeneeded = () => r.result.createObjectStore("trees");
    r.onsuccess = () => ok(r.result);
    r.onerror = () => bad(r.error);
  });
}
async function idbGet(key) {
  try {
    const db = await idb();
    return await new Promise((ok, bad) => {
      const r = db.transaction("trees").objectStore("trees").get(key);
      r.onsuccess = () => ok(r.result);
      r.onerror = () => bad(r.error);
    });
  } catch (e) { return undefined; }
}
async function idbPut(key, v) {
  try {
    const db = await idb();
    await new Promise((ok, bad) => {
      const tx = db.transaction("trees", "readwrite");
      if (v === undefined) tx.objectStore("trees").delete(key); else tx.objectStore("trees").put(v, key);
      tx.oncomplete = ok;
      tx.onerror = () => bad(tx.error);
    });
    return true;
  } catch (e) { return false; }
}
async function save() {
  if (!persistKey || !dirty) return;
  dirty = false;
  const t = dump(mount);
  const ok = await idbPut(persistKey, { mount, cwd, files: t.files, dirs: t.dirs, saved: Date.now() });
  postMessage({ t: "saved", ok });
}

// ------------------------------------------------------------------ the host

let host = null; // {token, programs}
const hostRuns = new Map();

// cclanHost is what internal/clan/host_js.go calls: run a program on the
// host and stream its output, or say why it cannot.
function installHost() {
  if (!host) { delete self.cclanHost; return; }
  self.cclanHost = {
    programs: host.programs || {},
    exec(name, args, opts) {
      const ctl = new AbortController();
      const out = opts && opts.out;
      const done = (async () => {
        const res = await fetch(host.base + "api/exec", {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-CClan-Token": host.token },
          body: JSON.stringify({ name, args: [...args] }),
          signal: ctl.signal,
        });
        if (!res.ok) {
          const j = await res.json().catch(() => ({ error: res.statusText }));
          return { code: 126, out: new Uint8Array(0), err: j.error || res.statusText };
        }
        return readExec(res, out);
      })();
      return { done, cancel: () => ctl.abort() };
    },
  };
}

// readExec reads api/exec's JSON lines; out(fd, bytes) streams them.
async function readExec(res, out) {
  const reader = res.body.getReader();
  const td = new TextDecoder();
  let buf = "", code = -1, collected = [], err = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (value) buf += td.decode(value, { stream: true });
    let i;
    while ((i = buf.indexOf("\n")) >= 0) {
      const line = buf.slice(0, i);
      buf = buf.slice(i + 1);
      if (!line) continue;
      const l = JSON.parse(line);
      if (l.o) { const b = enc.encode(l.o); if (out) out(1, b); else collected.push(b); }
      if (l.e) { const b = enc.encode(l.e); if (out) out(2, b); else err += l.e; }
      if (l.error) err += l.error;
      if (l.exit !== undefined) code = l.exit;
    }
    if (done) break;
  }
  let size = 0;
  for (const b of collected) size += b.length;
  const all = new Uint8Array(size);
  let off = 0;
  for (const b of collected) { all.set(b, off); off += b.length; }
  return { code, out: all, err };
}

// ------------------------------------------------------------- the program

let module = null;
let ready = null;   // a promise: the Go runtime is up
let running = null; // {id, handle}
let mount = "/";
let bootMs = 0;

async function compile(url) {
  const res = await fetch(url);
  if (!res.ok) throw new Error("could not load " + url + ": " + res.status);
  let body = res;
  if (url.endsWith(".gz")) {
    body = new Response(res.body.pipeThrough(new DecompressionStream("gzip")), { headers: { "Content-Type": "application/wasm" } });
  }
  try {
    return await WebAssembly.compileStreaming(body);
  } catch (e) {
    // a server that answers without application/wasm
    if (body.bodyUsed) throw e;
    return WebAssembly.compile(await body.arrayBuffer());
  }
}

function start() {
  ready = new Promise((ok, bad) => {
    const go = new Go();
    go.argv = ["cclan"];
    go.env = { HOME: "/home/you", USER: "you", CLICOLOR_FORCE: "1", TERM: "xterm-256color", COLUMNS: "100" };
    self.cclanReady = ok;
    go.exit = (code) => {
      self.cclan = undefined;
      ready = null;
      if (running) {
        postMessage({ t: "out", id: running.id, fd: 2, data: "cclan stopped (exit " + code + "); it restarts with the next command\n" });
        postMessage({ t: "exit", id: running.id, code: 70, ms: 0 });
        running = null;
      }
      postMessage({ t: "crashed", code });
    };
    WebAssembly.instantiate(module, go.importObject).then((inst) => {
      go.run(inst).catch((e) => bad(e));
    }, bad);
  });
  return ready;
}

async function run(msg) {
  const t0 = performance.now();
  if (!ready) start();
  await ready;
  const decoders = { 1: new TextDecoder(), 2: new TextDecoder() };
  const out = (fd, bytes) => postMessage({ t: "out", id: msg.id, fd, data: decoders[fd].decode(bytes, { stream: true }) });
  stdoutSink = out;
  try {
    process.chdir(msg.cwd || mount);
  } catch (e) {
    cwd = mount;
  }
  const env = Object.assign({ CLICOLOR_FORCE: "1", NO_COLOR: "" }, msg.env || {});
  if (env.NO_COLOR) delete env.CLICOLOR_FORCE; else delete env.NO_COLOR;
  const handle = self.cclan.run(msg.argv, msg.prog ? { stdin: "", env, out, prog: msg.prog } : { stdin: msg.stdin || "", env, out });
  running = { id: msg.id, handle };
  const code = await handle.done;
  if (running && running.id === msg.id) running = null;
  stdoutSink = null;
  postMessage({ t: "exit", id: msg.id, code, ms: performance.now() - t0 });
  save();
}

// fs requests from the shell: ls, cat, edit, completion, export.
function fsOp(op, a) {
  switch (op) {
    case "stat": {
      const n = lookup(a.path);
      return { dir: !!n.dir, size: n.dir ? n.dir.size : n.size, mtime: n.mtime };
    }
    case "ls": {
      const n = lookup(a.path);
      if (!n.dir) return [{ name: a.path.split("/").pop(), dir: false, size: n.size, mtime: n.mtime }];
      return [...n.dir.entries()].sort((x, y) => x[0] < y[0] ? -1 : 1)
        .map(([name, c]) => ({ name, dir: !!c.dir, size: c.dir ? c.dir.size : c.size, mtime: c.mtime }));
    }
    case "read": return dec.decode(readFile(a.path));
    case "write": writeFile(a.path, a.text); save(); return true;
    case "mkdir": {
      if (!a.parents) {
        const [parent, name] = parentOf(a.path);
        if (parent.dir.has(name)) throw fsError("EEXIST", a.path);
      }
      ensureDir(a.path);
      dirty = true; save();
      return true;
    }
    case "rm": {
      const [parent, name] = parentOf(a.path);
      const n = parent.dir.get(name);
      if (!n) throw fsError("ENOENT", a.path);
      if (n.dir && n.dir.size && !a.recursive) throw fsError("EISDIR", a.path);
      parent.dir.delete(name);
      dirty = true; save();
      return true;
    }
    case "resolve": return resolve(a.cwd || cwd, a.path || "");
    case "dump": {
      const t = dump(a.path || mount);
      return t;
    }
    case "load":
      load(a.mount, a.files, a.dirs);
      mount = a.mount;
      dirty = true;
      save();
      return true;
    case "info": return JSON.parse(self.cclan ? self.cclan.info(a.path || mount) : "{}");
    case "forget": persistKey && idbPut(persistKey, undefined); return true;
  }
  throw fsError("EINVAL", op);
}

self.onmessage = async (ev) => {
  const m = ev.data;
  try {
    switch (m.t) {
      case "init": {
        const t0 = performance.now();
        importScripts(m.loader);
        host = m.host || null;
        if (host) host.base = m.base;
        installHost();
        mount = m.mount;
        persistKey = m.persist || "";
        let restored = false;
        if (persistKey) {
          const saved = await idbGet(persistKey);
          if (saved && saved.files) {
            const files = {};
            for (const [k, v] of Object.entries(saved.files)) files[k] = v;
            mount = saved.mount;
            load(saved.mount, files, saved.dirs);
            restored = true;
          }
        }
        if (!restored) load(m.mount, m.files, m.dirs);
        module = await compile(m.wasm);
        const t1 = performance.now();
        await start();
        bootMs = performance.now() - t0;
        postMessage({ t: "ready", version: self.cclan.version, compileMs: t1 - t0, bootMs, mount, restored, cwd });
        break;
      }
      case "host":
        host = m.host;
        if (host) host.base = m.base;
        installHost();
        break;
      case "run":
        await run(m);
        break;
      case "cancel":
        if (running && running.id === m.id) running.handle.cancel();
        break;
      case "fs": {
        if (m.op === "info" && !self.cclan) await ready;
        let val, err;
        try { val = fsOp(m.op, m.args || {}); } catch (e) { err = e.code ? e.code + ": " + (m.args && m.args.path || "") : String(e && e.message || e); }
        postMessage({ t: "fsr", id: m.id, val, err });
        break;
      }
    }
  } catch (e) {
    postMessage({ t: "fatal", error: String(e && e.message || e), id: m.id });
  }
};
