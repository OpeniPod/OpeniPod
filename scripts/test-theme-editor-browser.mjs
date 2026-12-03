#!/usr/bin/env node
// Optional real-browser regression: no npm dependencies, no existing browser
// sessions or open ports touched. Run:
//   node --experimental-websocket scripts/test-theme-editor-browser.mjs
// Requires Node 20+, Go, and /usr/bin/chromium. Starts isolated loopback
// editor and headless Chromium on dynamically allocated ports; cleans up both.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { existsSync } from 'node:fs';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const pause = ms => new Promise(resolve => setTimeout(resolve, ms));
const childProcesses = [];
let socket;
let chromeProfile;

async function freePort() {
  const server = net.createServer();
  await new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(0, '127.0.0.1', resolve);
  });
  const port = server.address().port;
  await new Promise((resolve, reject) => server.close(err => err ? reject(err) : resolve()));
  return port;
}

function launch(binary, args, label) {
  const child = spawn(binary, args, {
    cwd: repoRoot,
    env: { ...process.env, GOTOOLCHAIN: process.env.GOTOOLCHAIN || 'local' },
    stdio: ['ignore', 'pipe', 'pipe'],
    detached: true,
  });
  let recentOutput = '';
  let spawnError;
  child.on('error', error => { spawnError = error; recentOutput += error.message; });
  for (const stream of [child.stdout, child.stderr]) {
    stream.on('data', data => {
      recentOutput = (recentOutput + String(data)).slice(-3000);
    });
  }
  childProcesses.push(child);
  return {
    child,
    label,
    output: () => recentOutput,
    error: () => spawnError?.message || (child.exitCode !== null ? `${label} exited ${child.exitCode}: ${recentOutput}` : ''),
  };
}

async function ready(description, probe, maximumMs = 18000) {
  const deadline = Date.now() + maximumMs;
  let lastError;
  while (Date.now() < deadline) {
    try {
      const value = await probe();
      if (value) return value;
    } catch (error) {
      lastError = error;
    }
    await pause(125);
  }
  throw new Error(`${description} was not ready${lastError ? `: ${lastError.message}` : ''}`);
}

function terminate(child) {
  if (!child?.pid) return;
  try { process.kill(-child.pid, 'SIGTERM'); } catch (error) {
    if (error.code !== 'ESRCH') throw error;
  }
}

const errors = [];
const badResponses = [];
let seq = 0;
const pending = new Map();

function handleCDP(event) {
  const message = JSON.parse(String(event.data));
  if (typeof message.id === 'number') {
    const request = pending.get(message.id);
    if (!request) return;
    pending.delete(message.id);
    clearTimeout(request.timer);
    if (message.error) request.reject(new Error(`${request.method}: ${message.error.message}`));
    else request.resolve(message.result ?? {});
    return;
  }
  if (message.method === 'Runtime.exceptionThrown') {
    const exception = message.params.exceptionDetails;
    errors.push(`JavaScript exception: ${exception.exception?.description ?? exception.text}`);
  }
  if (message.method === 'Runtime.consoleAPICalled' && ['error', 'assert'].includes(message.params.type)) {
    errors.push(`console.${message.params.type}: ${message.params.args.map(a => a.value ?? a.description).join(' ')}`);
  }
  if (message.method === 'Log.entryAdded' && message.params.entry.level === 'error') {
    errors.push(`browser log: ${message.params.entry.text}`);
  }
  if (message.method === 'Network.responseReceived' && message.params.response.status >= 400) {
    badResponses.push(`${message.params.response.status} ${message.params.response.url}`);
  }
  if (message.method === 'Network.loadingFailed' && !message.params.canceled &&
      message.params.errorText !== 'net::ERR_ABORTED') {
    errors.push(`network failure: ${message.params.errorText}`);
  }
}

function cdp(method, params = {}) {
  const id = ++seq;
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      pending.delete(id);
      reject(new Error(`CDP timeout: ${method}`));
    }, 10000);
    pending.set(id, { resolve, reject, timer, method });
    socket.send(JSON.stringify({ id, method, params }));
  });
}

async function evaluate(expression) {
  const result = await cdp('Runtime.evaluate', {
    expression, returnByValue: true, awaitPromise: true,
  });
  if (result.exceptionDetails) {
    throw new Error(`browser evaluation: ${result.exceptionDetails.exception?.description ?? result.exceptionDetails.text}`);
  }
  return result.result.value;
}

async function waitFor(message, expression) {
  return ready(message, async () => evaluate(expression), 10000);
}

function capture() {
  return `(() => {
    const summary = id => {
      const img = document.getElementById(id);
      return { src: img?.src || '', ready: !!img?.complete && img.naturalWidth===240,
        width: img?.naturalWidth, height: img?.naturalHeight };
    };
    return { tracks: summary('tracks-img'), playing: summary('playing-img') };
  })()`;
}

async function images() {
  return evaluate(capture());
}

async function waitImages(before, screens = ['tracks', 'playing'], height = 320) {
  return waitFor('updated PNG previews', `(() => {
    const before = ${JSON.stringify(before)};
    const screens = ${JSON.stringify(screens)};
    return screens.every(screen => {
      const img = document.getElementById(screen + '-img');
      return img.complete && img.naturalWidth===240 && img.naturalHeight===${height} && img.src!==before[screen].src;
    });
  })()`);
}

async function setControl(selector, value, eventName = 'input') {
  const applied = await evaluate(`(() => {
    const node = document.querySelector(${JSON.stringify(selector)});
    if (!node) return false;
    node.value=${JSON.stringify(String(value))};
    node.dispatchEvent(new Event(${JSON.stringify(eventName)}, { bubbles:true }));
    return node.value===${JSON.stringify(String(value))};
  })()`);
  assert.ok(applied, `could not set ${selector}=${value}`);
}

// A rendered PNG's selected track row begins at logical y=53. Its default
// height is 33, so (25,90) is background until track_row_height exceeds 37.
// This samples actual PNG pixels via canvas, not just JavaScript model values.
async function pixel(screen, x, y) {
  return evaluate(`(() => {
    const img = document.getElementById(${JSON.stringify(screen+'-img')});
    const canvas = document.createElement('canvas');
    canvas.width=img.naturalWidth;canvas.height=img.naturalHeight;
    const c=canvas.getContext('2d',{willReadFrequently:true});c.drawImage(img,0,0);
    return Array.from(c.getImageData(${x},${y},1,1).data).slice(0,3);
  })()`);
}

// Find a uniquely colored vinyl disc's pixel center so alignment is verified
// against the real Go-rendered preview, not merely the HTML select value.
async function vinylCenter(rgb) {
  return evaluate(`(() => {
    const img = document.getElementById('playing-img');
    const canvas=document.createElement('canvas');canvas.width=img.naturalWidth;canvas.height=img.naturalHeight;
    const context=canvas.getContext('2d',{willReadFrequently:true});context.drawImage(img,0,0);
    const d=context.getImageData(0,0,canvas.width,canvas.height).data;
    let total=0,sum=0;
    for (let y=45;y<180;y++) for(let x=0;x<240;x++) {
      const i=(y*240+x)*4;
      if(d[i]===${rgb[0]} && d[i+1]===${rgb[1]} && d[i+2]===${rgb[2]}) {sum+=x;total++;}
    }
    return total>25 ? {center:sum/total,count:total}:null;
  })()`);
}

// A small hash of artwork region pixels excludes changing progress/clock text
// and demonstrates that the record itself visibly rotates during playback.
async function vinylHash() {
  return evaluate(`(() => {
    const img=document.getElementById('playing-img');
    const canvas=document.createElement('canvas');canvas.width=img.naturalWidth;canvas.height=img.naturalHeight;
    const c=canvas.getContext('2d',{willReadFrequently:true});c.drawImage(img,0,0);
    const data=c.getImageData(0,45,240,135).data;
    let hash=2166136261;
    for(let i=0;i<data.length;i++){hash=Math.imul(hash^data[i],16777619)>>>0;}
    return hash;
  })()`);
}

async function main() {
  assert.equal(typeof WebSocket, 'function',
    'Node 20 requires --experimental-websocket: node --experimental-websocket scripts/test-theme-editor-browser.mjs');
  const httpPort = await freePort();
  const goBinary = process.env.GO_BINARY || (existsSync('/usr/local/go/bin/go') ? '/usr/local/go/bin/go' : 'go');
  const server = launch(goBinary,
    ['run', './cmd/theme-editor', '-port', String(httpPort)], 'theme editor');
  const editor = `http://127.0.0.1:${httpPort}`;
  await ready('theme editor HTTP', async () => {
    if (server.error()) throw new Error(server.error());
    const response = await fetch(editor + '/default');
    return response.ok;
  });

  chromeProfile = await mkdtemp(path.join(os.tmpdir(), 'openipod-editor-browser-'));
  const browser = launch(process.env.CHROMIUM || '/usr/bin/chromium', [
    '--headless=new', '--no-first-run', '--no-default-browser-check', '--disable-extensions',
    '--disable-sync', '--disable-background-networking', '--disable-dev-shm-usage',
    '--window-size=1440,900',
    `--user-data-dir=${chromeProfile}`,
    '--remote-debugging-address=127.0.0.1', '--remote-debugging-port=0',
    'about:blank',
  ], 'private Chromium');
  // Chromium chooses its own free CDP port and records it in this private
  // profile. No fixed debug port or interaction with an existing browser.
  const debugPort = await ready('Chromium DevToolsActivePort', async () => {
    if (browser.error()) throw new Error(browser.error());
    const contents = await readFile(path.join(chromeProfile, 'DevToolsActivePort'), 'utf8');
    const port = Number(contents.split('\n', 1)[0]);
    return Number.isInteger(port) && port > 0 && port < 65536 ? port : false;
  });
  const targets = await ready('Chromium CDP', async () => {
    if (browser.error()) throw new Error(browser.error());
    const response = await fetch(`http://127.0.0.1:${debugPort}/json/list`);
    if (!response.ok) return null;
    const list = await response.json();
    return list.find(item => item.type === 'page' && item.url === 'about:blank');
  });
  socket = new WebSocket(targets.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    socket.addEventListener('open', resolve, { once: true });
    socket.addEventListener('error', reject, { once: true });
  });
  socket.addEventListener('message', handleCDP);
  for (const command of ['Page.enable', 'Runtime.enable', 'Log.enable', 'Network.enable']) {
    await cdp(command);
  }
  await cdp('Emulation.setDeviceMetricsOverride', {
    width: 1440, height: 900, deviceScaleFactor: 1, mobile: false,
  });
  await cdp('Page.navigate', { url: editor + '/' });
  await waitFor('both initial previews', `(() => {
    return ['tracks-img','playing-img'].every(id => {
      const img=document.getElementById(id);
      return img && img.complete && img.naturalWidth===240 && img.naturalHeight===480;
    });
  })()`);
  console.log('PASS: both native-renderer PNG previews loaded in isolated Chromium');

  // Editor appearance is independent from the exported player theme.
  const originalTheme = await evaluate('JSON.stringify(theme)');
  const appearance = async () => evaluate('({mode:document.documentElement.dataset.editorTheme, background:getComputedStyle(document.documentElement).backgroundColor})');
  assert.deepEqual(await appearance(), {mode:'light',background:'rgb(245, 246, 248)'});
  const previewBackground = await pixel('playing', 0, 0);
  assert.deepEqual(previewBackground, [18,17,43], 'native preview must not draw a status strip');
  const screenshotDir = process.env.OPENIPOD_BROWSER_SCREENSHOTS;
  async function screenshot(name) {
    if (!screenshotDir) return;
    await mkdir(screenshotDir, {recursive:true});
    const result = await cdp('Page.captureScreenshot', {format:'png'});
    await writeFile(path.join(screenshotDir, name), Buffer.from(result.data,'base64'));
  }
  await screenshot('editor-light.png');
  await evaluate("document.getElementById('editor-theme').click()");
  assert.deepEqual(await appearance(), {mode:'dark',background:'rgb(10, 18, 32)'});
  assert.equal(await evaluate('JSON.stringify(theme)'), originalTheme);
  assert.deepEqual(await pixel('playing', 0, 0), previewBackground);
  await screenshot('editor-dark.png');
  await cdp('Page.reload', {});
  await waitFor('dark appearance restored after reload', `document.documentElement.dataset.editorTheme==='dark' && document.getElementById('playing-img')?.naturalHeight===480`);
  await evaluate("document.getElementById('editor-theme').click()");
  assert.equal((await appearance()).mode, 'light');
  assert.equal(await evaluate('JSON.stringify(theme)'), originalTheme);
  assert.equal(await evaluate("document.querySelectorAll('#order .order-row').length"), 5);
  assert.equal(await evaluate("document.querySelector('#artwork').textContent.includes('Seek buttons')"), false);
  console.log('PASS: light/dark switch persists, player palette is independent, native preview has no extra panel');
  const beforeHeight = await images();
  await setControl('#height', 320, 'change');
  await waitImages(beforeHeight);


  // Track row geometry: inspect actual pixels just below the old row bottom.
  const before = await images();
  const oldPixel = await pixel('tracks', 25, 90);
  await setControl('#layout .field:nth-child(5) input', 42);
  await waitImages(before);
  const newPixel = await pixel('tracks', 25, 90);
  assert.notDeepEqual(newPixel, oldPixel, 'track-row-height control did not move the rendered row boundary');
  console.log('PASS: track row height moves a pixel-verified row boundary');

  await setControl('#artwork select', 'vinyl');
  await setControl('#artwork .field:nth-child(3) input', 64);
  await setControl('#vinyl input[type=color]', '#fa04b0');
  await setControl('#artwork .field:nth-child(2) select', 'left');
  await waitFor('vinyl at left', `(() => {
    const img=document.getElementById('playing-img');
    return img?.complete && img.naturalWidth===240 && document.querySelector('#artwork select')?.value==='vinyl';
  })()`);
  // Wait for the debounced Go preview to finish, not only the DOM change.
  await pause(450);
  const left = await vinylCenter([250,4,176]);
  assert.ok(left?.count > 25, 'left-aligned vinyl color not found in rendered image');
  await setControl('#artwork .field:nth-child(2) select', 'right');
  // The animation timer also publishes PNGs while playing: a changed URL
  // alone is insufficient proof that the debounced alignment reached Go.
  const right = await ready('right-aligned vinyl disc pixels', async () => {
    const item = await vinylCenter([250,4,176]);
    return item?.count > 25 && item.center - left.center > 80 ? item : false;
  }, 6000);
  assert.ok(right?.count > 25 && right.center - left.center > 80,
    `vinyl artwork alignment did not move disc right: left=${JSON.stringify(left)} right=${JSON.stringify(right)}`);
  console.log(`PASS: artwork alignment moved real vinyl disc center x=${left.center.toFixed(1)} -> ${right.center.toFixed(1)}`);

  // The animation timer must change vinyl pixels, not merely a seek label.
  await setControl('#position', 32);
  await pause(450);
  const firstHash = await vinylHash();
  const firstPosition = await evaluate('positionMs');
  const moved = await ready('playing vinyl rotation', async () => {
    const hash = await vinylHash();
    return hash !== firstHash ? hash : false;
  }, 5000);
  const secondPosition = await evaluate('positionMs');
  assert.ok(moved !== firstHash && secondPosition > firstPosition,
    'vinyl PNG did not rotate while its timer advanced');
  console.log('PASS: playing vinyl artwork actually animates as position advances');

  await setControl('#status', 'paused', 'change');
  await setControl('#position', 73);
  await waitFor('paused at 01:13', `(() => document.getElementById('time-label').textContent === '01:13')()`);
  await pause(400);
  const stationaryHash = await vinylHash();
  await pause(600);
  assert.equal(await vinylHash(), stationaryHash, 'paused vinyl rendered different pixels without input');
  await setControl('#track', '2', 'change');
  await waitFor('paused track switch resetting position', `(() => {
    return document.getElementById('track').value==='2' &&
      document.getElementById('time-label').textContent==='00:00' &&
      document.getElementById('position').value==='0';
  })()`);
  await pause(500);
  assert.equal(await evaluate('document.getElementById("time-label").textContent'), '00:00');
  console.log('PASS: paused track switch resets position to 00:00; playback stays paused');

  const clicked = await evaluate(`(() => {document.getElementById('reset').click();return true;})()`);
  assert.ok(clicked);
  await waitFor('default reset in editor', `(() => {
    return document.querySelector('#identity input')?.value==='Default' &&
      document.querySelector('#artwork select')?.value==='cover' &&
      document.querySelectorAll('#layout input[type=number]')[4]?.value==='33' &&
      document.querySelector('#colors input[type=color]')?.value==='#12112b';
  })()`);
  await ready('Go-rendered default background after reset', async () => {
    const sampled = await pixel('tracks', 0, 200);
    return sampled.join(',') === '18,17,43' ? sampled : false;
  });
  // The selected demo track may have changed, so compare the documented
  // default dimensions rather than stale selected-row pixels from track #1.
  console.log('PASS: reset restores builtin controls and real PNG background');

  // Capture HTTP errors including favicon and browser-side JavaScript errors.
  await pause(350);
  assert.deepEqual(badResponses, [], `browser received HTTP >= 400: ${badResponses.join('; ')}`);
  assert.deepEqual(errors, [], `browser console/runtime errors: ${errors.join('; ')}`);
  console.log('PASS: no favicon 404, browser console error, or JavaScript exception');
  console.log('PASS: browser regression complete; all child processes will be stopped');
}

try {
  await main();
} catch (error) {
  console.error('FAIL:', error.stack ?? error);
  process.exitCode = 1;
} finally {
  if (socket) socket.close();
  for (const child of childProcesses.reverse()) terminate(child);
  await pause(250);
  if (chromeProfile) await rm(chromeProfile, { recursive: true, force: true });
}
